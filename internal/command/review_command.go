package command

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	requirement "github.com/ast-metrics/ast-metrics/internal/analyzer/requirement"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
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
	// Output is a file to save the review to. Its extension selects the format,
	// .html being the page that compares the architecture and the functions.
	Output string
	// root is the repository under review
	root string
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
		return fmt.Errorf("use a positive --limit or 0 to show all regressions")
	}
	switch strings.ToLower(strings.TrimSpace(c.Format)) {
	case "", "text", "terminal", "markdown", "json":
	default:
		return fmt.Errorf("unknown format %q. Use --format text, markdown or json", c.Format)
	}
	if c.Output != "" && !reviewOutputs[strings.ToLower(filepath.Ext(c.Output))] {
		return fmt.Errorf("cannot save the review to %q. Use a file ending in .html, .md, .json, .sarif or .txt", c.Output)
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
			c.root = repository.Path
			return c.finish(&result)
		}
	} else {
		log.Debugf("merge-base unavailable, comparing directly with %s: %v", baseRef, err)
	}

	// Keep the cache local to review, even if the caller reuses its configuration.
	c.root = repository.Path
	config := *c.Configuration
	config.ReviewCacheDir = reviewCacheDir(&repository)
	config.FileDiscovery = nil
	c.Configuration = &config

	defer scm.RemoveWorktreesOnInterrupt()()
	headFiles, worktree, err := c.prepareComparison(&repository, comparisonPoint)
	if err != nil {
		return err
	}
	defer repository.RemoveWorktree(worktree)
	baseFiles, err := c.analyzeBase(worktree, repository.Path)
	if err != nil {
		return err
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

	violations, err := c.newViolations(headFiles, baseFiles, repository.Path, worktree)
	if err != nil {
		return err
	}
	result.AppendFindings(violations)

	// Architecture reads the repository independently. History mutates the
	// parsed files, so only start it once all other consumers are done.
	var checks sync.WaitGroup
	var architecture []review.Finding
	checks.Go(func() { architecture = architectureFindings(repository.Path, comparisonPoint) })
	result.Footprint = communityFootprint(&repository, headFiles, baseFiles, worktree, comparisonPoint, written)
	checks.Wait()
	result.AppendFindings(architecture)
	result.AppendFindings(review.FootprintFindings(result.Footprint))
	result.Explain(written, decisionsIn(repository.Path, result.Regressions))

	return c.finish(&result)
}

// Prepare the detached base while parsing the current files. Keep the two
// parses sequential because the runners carry the active configuration.
func (c *ReviewCommand) prepareComparison(repo *scm.GitRepository, ref string) ([]*pb.File, string, error) {
	var checkout sync.WaitGroup
	var worktree string
	var checkoutErr error
	add := func() { worktree, checkoutErr = repo.AddWorktree(ref) }
	parallel := tempOutsideRepo(repo.Path)
	if parallel {
		checkout.Go(add)
	}
	files, err := c.analyze(c.Configuration)
	checkout.Wait()
	if err != nil {
		if worktree != "" {
			repo.RemoveWorktree(worktree)
		}
		return nil, "", err
	}
	if !parallel {
		add()
	}
	return files, worktree, checkoutErr
}

// A checkout inside the source tree could be picked up by file discovery.
func tempOutsideRepo(root string) bool {
	tmp, err := filepath.Abs(os.TempDir())
	if err != nil {
		return false
	}
	tmp, err = filepath.EvalSymlinks(tmp)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, tmp)
	return err == nil && !filepath.IsLocal(rel)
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
	sources := []string{}
	for _, source := range c.Configuration.SourcesToAnalyzePath {
		rel, err := filepath.Rel(repositoryRoot, source)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil, fmt.Errorf("source %q is outside the git repository %q", source, repositoryRoot)
		}
		sources = append(sources, filepath.Join(worktree, rel))
	}
	return configurationFor(c.Configuration, sources)
}

// configurationFor is the configuration of another version of the project, whose
// sources are elsewhere. It is nil when none of them exists in that version.
func configurationFor(current *configuration.Configuration, sources []string) (*configuration.Configuration, error) {
	config := *current
	config.FileDiscovery = nil
	config.SourcesToAnalyzePath = nil
	for _, source := range sources {
		if _, err := os.Stat(source); err == nil {
			config.SourcesToAnalyzePath = append(config.SourcesToAnalyzePath, source)
		}
	}
	if len(config.SourcesToAnalyzePath) == 0 {
		return nil, nil
	}
	// The scopes of the head configuration point at the working tree. The other
	// version has its own project configuration files, next to its sources, and
	// it is the one its metrics must be produced with.
	if err := config.ResolveScopes(); err != nil {
		return nil, err
	}
	return &config, nil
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

func reviewCacheDir(repository *scm.GitRepository) string {
	if os.Getenv("AST_METRICS_REVIEW_CACHE") == "off" {
		return ""
	}
	build := codegraph.BuildID()
	common, err := repository.CommonDir()
	if err != nil || !filepath.IsAbs(common) || build == "" {
		return ""
	}
	root := filepath.Join(common, reviewCacheName)
	dir := filepath.Join(root, build)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return ""
	}
	pruneReviewCache(root)
	return dir
}

// reviewCacheName is the directory of the parsed files, beside git's own data.
const reviewCacheName = "ast-metrics-review"

const (
	reviewCacheAge   = 30 * 24 * time.Hour
	reviewCacheSweep = 24 * time.Hour
)

// pruneReviewCache drops, at most once a day, the entries written over a month
// ago, by this build or another. One still in use is simply parsed again.
func pruneReviewCache(root string) {
	marker := filepath.Join(root, ".pruned")
	if info, err := os.Stat(marker); err == nil && time.Since(info.ModTime()) < reviewCacheSweep {
		return
	}
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		return
	}
	now := time.Now()
	_ = os.Chtimes(marker, now, now)
	builds, _ := os.ReadDir(root)
	for _, build := range builds {
		if !build.IsDir() {
			continue
		}
		dir := filepath.Join(root, build.Name())
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > reviewCacheAge {
				_ = os.Remove(filepath.Join(dir, entry.Name()))
			}
		}
		if info, err := build.Info(); err == nil && time.Since(info.ModTime()) > reviewCacheAge {
			_ = os.Remove(dir) // Only when empty.
		}
	}
}

func (c *ReviewCommand) analyzeBase(worktree, root string) ([]*pb.File, error) {
	config, err := c.configurationForBase(worktree, root)
	// All requested paths can be new in this change.
	if err != nil || config == nil {
		return nil, err
	}
	return c.analyze(config)
}

func (c *ReviewCommand) newViolations(headFiles, baseFiles []*pb.File, root, worktree string) ([]review.Finding, error) {
	// New lint violations (only when requirements are configured)
	if c.Configuration.Requirements == nil {
		return nil, nil
	}
	// The base is judged by the rules of today, so that a rule added or
	// tightened does not turn old code into a regression. They govern the
	// sources of the working tree: they have to follow them to the base.
	baseRules, err := configurationOfRevision(c.Configuration, worktree)
	if err != nil {
		return nil, err
	}
	headOutcomes := c.evaluateRequirements(headFiles, c.Configuration)
	baseOutcomes := c.evaluateRequirements(baseFiles, baseRules)
	return review.DiffLint(headOutcomes, baseOutcomes, root, worktree), nil
}
