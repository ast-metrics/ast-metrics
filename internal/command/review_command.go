package command

import (
	"fmt"
	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	requirement "github.com/ast-metrics/ast-metrics/internal/analyzer/requirement"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/report"
	"github.com/ast-metrics/ast-metrics/internal/review"
	"github.com/ast-metrics/ast-metrics/internal/scm"
	pb "github.com/ast-metrics/ast-metrics/pb"
	log "github.com/sirupsen/logrus"
)

// ReviewCommand compares the current working tree with a base git reference
// and reports only new or worsened findings, like a pull request check.
type ReviewCommand struct {
	Configuration *configuration.Configuration
	runners       []engine.Engine
	out           io.Writer

	// BaseRef is the git reference to compare against (e.g. origin/main).
	// Empty means: first of origin/main, origin/master, main, master.
	BaseRef string
	// Format of the stdout output: text, markdown or json
	Format string
	// FailOn makes the command exit with an error when a regression of at
	// least this severity exists: high, medium, any or never (default)
	FailOn string
	// MaxFindings caps text and markdown outputs (json and sarif are complete)
	MaxFindings int

	ReportMarkdown string
	ReportJson     string
	ReportSarif    string
	// ReportSarifMaxLevel caps the level of the SARIF results: error, warning or
	// note. Empty keeps the level derived from the severity of the regression.
	ReportSarifMaxLevel string
}

func NewReviewCommand(configuration *configuration.Configuration, out io.Writer, runners []engine.Engine) *ReviewCommand {
	return &ReviewCommand{
		Configuration: configuration,
		runners:       runners,
		out:           out,
		Format:        "text",
		FailOn:        "never",
		MaxFindings:   5,
	}
}

var defaultBaseRefs = []string{"origin/main", "origin/master", "main", "master"}

func (c *ReviewCommand) validateOptions() error {
	if err := review.ValidateGate(c.FailOn); err != nil {
		return err
	}
	if c.MaxFindings < 0 {
		return fmt.Errorf("use a positive --max-findings or 0 to show all regressions")
	}
	switch strings.ToLower(strings.TrimSpace(c.Format)) {
	case "", "text", "terminal", "markdown", "json":
	default:
		return fmt.Errorf("unknown format %q. Use --format text, markdown or json", c.Format)
	}
	if len(c.Configuration.SourcesToAnalyzePath) == 0 {
		return fmt.Errorf("please provide a path to analyze")
	}

	return nil
}

func (c *ReviewCommand) Execute() error {
	if err := c.validateOptions(); err != nil {
		return err
	}
	// The files are compared by their path in the repository, which git names
	// through symbolic links.
	if err := c.followLinks(); err != nil {
		return err
	}

	repository, err := scm.NewGitRepositoryFromPath(c.Configuration.SourcesToAnalyzePath[0])
	if err != nil {
		return fmt.Errorf("the review command requires a git repository: %w", err)
	}

	baseRef, baseSha, err := c.resolveBase(&repository)
	if err != nil {
		return err
	}

	headSha, err := repository.ResolveRef("HEAD")
	if err != nil {
		return fmt.Errorf("cannot resolve HEAD: %w", err)
	}

	// Compare against the merge-base so that commits landed on the base
	// branch after the fork point are not attributed to this change.
	comparisonPoint := baseSha
	if mergeBase, err := repository.MergeBase(baseSha, headSha); err == nil {
		comparisonPoint = mergeBase
		// Avoid parsing two identical trees. Reuse the normal result and
		// report writers, including the empty arrays and methodology version.
		if mergeBase == headSha && c.canSkipComparison(repository.Path) && repository.MatchesTree(mergeBase) {
			result := review.Compare(nil, nil, "", "", review.DefaultOptions())
			result.BaseRef, result.BaseSha, result.HeadSha = baseRef, comparisonPoint, headSha
			return c.finish(&result)
		}
	} else {
		log.Debugf("merge-base unavailable, comparing directly with %s: %v", baseRef, err)
	}

	// Keep the cache local to review, even if the caller reuses its configuration.
	config := *c.Configuration
	config.ReviewCacheDir = reviewCacheDir(&repository)
	config.FileDiscovery = nil
	c.Configuration = &config

	// Analyze the current working tree
	headFiles, err := c.analyze(c.Configuration)
	if err != nil {
		return err
	}

	// Analyze the base version in an isolated, detached worktree so the
	// user's working tree is never touched
	worktree, err := repository.AddWorktree(comparisonPoint)
	if err != nil {
		return err
	}
	defer repository.RemoveWorktree(worktree)

	baseConfig, err := c.configurationForBase(worktree, repository.Path)
	if err != nil {
		return err
	}
	var baseFiles []*pb.File
	if baseConfig != nil {
		baseFiles, err = c.analyze(baseConfig)
		if err != nil {
			return err
		}
	}

	// The lines the change wrote: a function it did not write a line of is
	// not its doing, whatever a rename did to its key.
	var written review.Lines
	if lines, err := repository.ChangedLines(comparisonPoint); err == nil {
		written = lines
	} else {
		log.Debugf("the lines of the change are unknown, every function is judged: %v", err)
	}

	// Compute findings
	result := review.CompareChange(headFiles, baseFiles, repository.Path, worktree, written, review.DefaultOptions())
	result.BaseRef = baseRef
	result.BaseSha = comparisonPoint
	result.HeadSha = headSha

	// New lint violations (only when requirements are configured)
	if c.Configuration.Requirements != nil {
		// The base is judged by the rules of today, so that a rule added or
		// tightened does not turn old code into a regression. They govern the
		// sources of the working tree: they have to follow them to the base.
		baseRules, err := configurationOfRevision(c.Configuration, worktree)
		if err != nil {
			return err
		}
		headOutcomes := c.evaluateRequirements(headFiles, c.Configuration)
		baseOutcomes := c.evaluateRequirements(baseFiles, baseRules)
		result.AppendFindings(review.DiffLint(headOutcomes, baseOutcomes, repository.Path, worktree))
	}

	// What the change did to the architecture, and what it wrote twice
	result.AppendFindings(architectureFindings(repository.Path, comparisonPoint))

	// Where the change lands among the communities of the code. It comes
	// last: reading the history writes the commits into the files, and no
	// finding above must see them.
	result.Footprint = communityFootprint(&repository, headFiles, baseFiles, worktree, comparisonPoint, written)
	result.AppendFindings(review.FootprintFindings(result.Footprint))

	return c.finish(&result)
}

// Write the reports even when the CI policy requires a nonzero exit.
func (c *ReviewCommand) finish(result *review.Result) error {
	result.Gate = result.EvaluateGate(c.FailOn)

	if err := c.render(result); err != nil {
		return err
	}

	if level := strings.ToLower(strings.TrimSpace(c.FailOn)); result.Gate == "incomplete" && level != "" && level != "never" {
		return fmt.Errorf("review incomplete because of syntax errors. Files affected: %d", len(result.ParseErrors))
	}
	if result.Gate == "failed" {
		return fmt.Errorf("quality gate failed with --fail-on %s (%d high, %d medium, %d low)", c.FailOn,
			result.Summary.High, result.Summary.Medium, result.Summary.Low)
	}
	return nil
}

// Invalid sources must still be rejected by configurationForBase. Configured
// rules may use inputs outside the tree, so keep evaluating them as usual.
func (c *ReviewCommand) canSkipComparison(root string) bool {
	if c.Configuration.Requirements != nil {
		return false
	}
	for _, source := range c.Configuration.SourcesToAnalyzePath {
		rel, err := filepath.Rel(root, source)
		if err != nil || strings.HasPrefix(rel, "..") {
			return false
		}
		if _, err := os.Stat(source); err != nil {
			return false
		}
	}
	return true
}

func (c *ReviewCommand) resolveBase(repository *scm.GitRepository) (string, string, error) {
	if c.BaseRef != "" {
		sha, err := repository.ResolveRef(c.BaseRef)
		if err != nil {
			return "", "", fmt.Errorf("cannot resolve base %q. Check the branch name or use --base HEAD for local edits", c.BaseRef)
		}
		return c.BaseRef, sha, nil
	}
	for _, ref := range defaultBaseRefs {
		if sha, err := repository.ResolveRef(ref); err == nil {
			return ref, sha, nil
		}
	}
	return "", "", fmt.Errorf("cannot find a base branch (tried %s). Use --base HEAD for local edits or --base <branch> for a branch comparison", strings.Join(defaultBaseRefs, ", "))
}

func (c *ReviewCommand) analyze(config *configuration.Configuration) ([]*pb.File, error) {
	parsed, err := engine.ParseFiles(config, c.runners)
	if err != nil {
		return nil, err
	}
	review.FillChecksums(parsed)
	return analyzer.AnalyzeFiles(parsed, nil), nil
}

// followLinks names the sources by the directory they lead to.
func (c *ReviewCommand) followLinks() error {
	config := *c.Configuration
	config.SourcesToAnalyzePath = nil
	same := true
	for _, source := range c.Configuration.SourcesToAnalyzePath {
		target := resolved(source)
		if absolute, err := filepath.Abs(source); err != nil || absolute != target {
			same = false
		}
		config.SourcesToAnalyzePath = append(config.SourcesToAnalyzePath, target)
	}
	if same {
		return nil
	}
	config.FileDiscovery = nil
	if err := config.ResolveScopes(); err != nil {
		return err
	}
	c.Configuration = &config
	return nil
}

// configurationForBase maps the analyzed sources into the base worktree.
// Returns nil when none of the source paths exist in the base version.
func (c *ReviewCommand) configurationForBase(worktree string, repositoryRoot string) (*configuration.Configuration, error) {
	baseConfig := *c.Configuration
	baseConfig.FileDiscovery = nil

	sources := []string{}
	for _, source := range c.Configuration.SourcesToAnalyzePath {
		rel, err := filepath.Rel(repositoryRoot, source)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil, fmt.Errorf("source %q is outside the git repository %q", source, repositoryRoot)
		}
		mapped := filepath.Join(worktree, rel)
		if _, err := os.Stat(mapped); err != nil {
			// the directory does not exist in the base version
			continue
		}
		sources = append(sources, mapped)
	}
	if len(sources) == 0 {
		return nil, nil
	}
	baseConfig.SourcesToAnalyzePath = sources
	// The scopes of the head configuration point at the working tree. The base
	// version has its own project configuration files, in the worktree, and it
	// is the one the base metrics must be produced with.
	if err := baseConfig.ResolveScopes(); err != nil {
		return nil, err
	}

	return &baseConfig, nil
}

func (c *ReviewCommand) evaluateRequirements(files []*pb.File, config *configuration.Configuration) []requirement.RuleOutcome {
	if c.Configuration.Requirements == nil || len(files) == 0 {
		return nil
	}
	aggregator := analyzer.NewAggregator(files, nil)
	// One aggregate per analyzed source, so that a project holding its own
	// requirements is judged on its own metrics.
	aggregator.WithAnalyzedPaths(config.SourcesToAnalyzePath)
	projectAggregated := aggregator.Aggregates()
	evaluator := requirement.NewScopedRequirementsEvaluator(config)
	if baselinePath := requirement.ResolveBaselinePath(c.Configuration.Requirements.Baseline); baselinePath != "" {
		if baseline, err := requirement.LoadBaseline(baselinePath); err == nil {
			evaluator.Baseline = baseline
		}
	}
	evaluation := evaluator.Evaluate(files, requirement.ProjectAggregated{
		ProjectCtx: buildProjectContext(projectAggregated),
		ByScope:    buildProjectContexts(projectAggregated),
	})
	return evaluation.Errors
}

func (c *ReviewCommand) render(result *review.Result) error {
	switch strings.ToLower(strings.TrimSpace(c.Format)) {
	case "", "text", "terminal":
		fmt.Fprint(c.out, result.Text(c.MaxFindings))
	case "markdown":
		fmt.Fprint(c.out, result.Markdown(c.MaxFindings))
	case "json":
		out, err := result.JSON()
		if err != nil {
			return err
		}
		fmt.Fprint(c.out, out)
	default:
		return fmt.Errorf("unknown format %q (expected text, markdown or json)", c.Format)
	}

	if c.ReportMarkdown != "" {
		if err := report.WriteFile(c.ReportMarkdown, []byte(result.Markdown(c.MaxFindings)), 0644); err != nil {
			return err
		}
	}
	if c.ReportJson != "" {
		out, err := result.JSON()
		if err != nil {
			return err
		}
		if err := report.WriteFile(c.ReportJson, []byte(out), 0644); err != nil {
			return err
		}
	}
	if c.ReportSarif != "" {
		if _, err := report.GenerateSarifFromOutcomes(c.ReportSarif, result.ToRuleOutcomes(), c.ReportSarifMaxLevel); err != nil {
			return err
		}
	}
	return nil
}

// architectureFindings reads what the change did to the architecture since
// a revision: the cycles it closed or opened between components, and the
// lines it wrote that existed already. It says nothing when the
// architecture cannot be read.
func architectureFindings(path, since string) []review.Finding {
	change, err := architecture.Check(path, since)
	if err != nil {
		log.Debugf("architecture left out of the review: %v", err)
		return nil
	}
	var findings []review.Finding
	for _, fact := range change.Facts {
		file := ""
		if len(fact.Samples) > 0 {
			file = fact.Samples[0][0]
		}
		switch fact.Kind {
		case arch.Cycle:
			message := fmt.Sprintf("%s now imports %s, which already depends on it: a cycle between two components", fact.From, fact.To)
			var cyclePath []string
			if len(fact.Path) > 1 {
				cyclePath = append([]string{fact.From}, fact.Path...)
				message += " (the way back: " + strings.Join(fact.Path, " → ") + ")"
			}
			findings = append(findings, review.Finding{
				Kind: review.KindRegression, Severity: review.SeverityMedium, Rule: "architecture.cycle", File: file, Subject: fact.From,
				CyclePath: cyclePath, Message: message, Suggestion: "Move the code both sides need to where both can import it, rather than keep the import.",
				Before: float64(change.Before), After: float64(change.After),
			})
		case arch.Untangled:
			findings = append(findings, review.Finding{
				Kind: review.KindImprovement, Severity: review.SeverityLow, Rule: "architecture.cycle", File: fact.From, Subject: fact.From,
				Message: fmt.Sprintf("%s no longer imports %s: a cycle between two components is gone", fact.From, fact.To),
				Before:  float64(change.Before), After: float64(change.After),
			})
		}
	}
	for i, paste := range change.Copies {
		// The longest come first: past ten, the review says enough.
		if i == 10 {
			break
		}
		findings = append(findings, review.Finding{
			Kind: review.KindRegression, Severity: review.SeverityLow, Rule: "architecture.copy", File: paste.File, Line: paste.Line,
			Message:    fmt.Sprintf("%d lines written here already exist in %s:%d", paste.Lines, paste.In, paste.At),
			Suggestion: "Call what is there, or move it to a place both can import, rather than keep a copy.",
			After:      float64(paste.Lines),
		})
	}
	return findings
}

// communityFootprint projects the change onto the communities of the code as
// it stands, computed the way the report computes them, the history of the
// year included. The commits of the change itself are left out of that
// history: a branch would otherwise agree with itself.
func communityFootprint(repository *scm.GitRepository, headFiles, baseFiles []*pb.File, worktree, since string, written review.Lines) *analyzer.CommunityFootprint {
	if len(written) == 0 || len(headFiles) == 0 {
		return nil
	}
	summaries := analyzer.NewGitAnalyzer().Start(headFiles)
	if own, err := repository.CommitsBetween(since, "HEAD"); err == nil {
		forgetCommits(headFiles, own)
	} else {
		log.Debugf("the commits of the change are counted in the history: %v", err)
	}
	renamed, err := repository.Renames(since)
	if err != nil {
		log.Debugf("the files the change moved are unknown: %v", err)
	}
	return analyzer.FootprintOfChange(analyzer.CommunitiesOf(headFiles, summaries), analyzer.CodeChange{
		Base: baseFiles, HeadRoot: repository.Path, BaseRoot: worktree, Written: written, Renamed: renamed,
	})
}

// forgetCommits takes commits, named by their full hash, out of the history
// the files carry, which names them by an abbreviated one.
func forgetCommits(files []*pb.File, hashes []string) {
	if len(hashes) == 0 {
		return
	}
	prefixes := map[int]map[string]bool{}
	forgotten := func(short string) bool {
		if prefixes[len(short)] == nil {
			prefixes[len(short)] = map[string]bool{}
			for _, hash := range hashes {
				if len(hash) >= len(short) {
					prefixes[len(short)][hash[:len(short)]] = true
				}
			}
		}
		return prefixes[len(short)][short]
	}
	for _, file := range files {
		if file == nil || file.Commits == nil {
			continue
		}
		kept := file.Commits.Commits[:0]
		for _, commit := range file.Commits.Commits {
			if commit == nil || !forgotten(commit.Hash) {
				kept = append(kept, commit)
			}
		}
		file.Commits.Count -= int32(len(file.Commits.Commits) - len(kept))
		file.Commits.Commits = kept
	}
}

func reviewCacheDir(repository *scm.GitRepository) string {
	if os.Getenv("AST_METRICS_REVIEW_CACHE") == "off" {
		return ""
	}
	build := codegraph.BuildID()
	common, err := repository.CommonDir()
	if err != nil || !filepath.IsAbs(common) || build == "" {
		return ""
	}
	dir := filepath.Join(common, "ast-metrics-review", build)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return ""
	}
	return dir
}
