package report

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/i18n"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// maintainabilityRefactorThreshold is the Maintainability Index below which a
// class is worth refactoring first. It matches the threshold already used to
// build the refactoring suggestions.
const maintainabilityRefactorThreshold = 65

// nbTopRisks is how many hotspots the summary lists. Enough to act on, short
// enough to stay readable in a terminal or a CI log.
const nbTopRisks = 5

// SummaryReportGenerator writes a plain-text summary of the analysis.
//
// It is the report you get when you ask for no other one: unlike the other
// generators it writes to a stream instead of a file, so that a run always
// produces something readable, in a terminal as well as in a CI log, without
// creating a file nobody asked for.
//
// The sections are ordered by what AST Metrics knows that a line counter does
// not: maintainability, bug probability and coupling come first, raw counters
// last.
type SummaryReportGenerator struct {
	Writer     io.Writer
	Translator *i18n.Translator
}

func NewSummaryReportGenerator(writer io.Writer) Reporter {
	return &SummaryReportGenerator{Writer: writer}
}

// NewSummaryReportGeneratorForLanguage returns a summary generator rendering
// its labels in lang, falling back to English when lang is empty or unknown.
func NewSummaryReportGeneratorForLanguage(writer io.Writer, lang string) Reporter {
	return &SummaryReportGenerator{Writer: writer, Translator: i18n.New(lang)}
}

func (v *SummaryReportGenerator) translator() *i18n.Translator {
	if v.Translator == nil {
		return i18n.Default()
	}
	return v.Translator
}

// Generate prints the summary. It returns no GeneratedReport: nothing durable
// has been produced, so the views listing the generated files stay untouched.
func (v *SummaryReportGenerator) Generate(files []*pb.File, projectAggregated analyzer.ProjectAggregated) ([]GeneratedReport, error) {
	if v.Writer == nil {
		return nil, nil
	}

	if _, err := io.WriteString(v.Writer, v.Render(files, projectAggregated)); err != nil {
		return nil, err
	}

	return nil, nil
}

// Render builds the summary. It is kept separate from Generate so the layout
// can be asserted in tests without going through a stream.
func (v *SummaryReportGenerator) Render(files []*pb.File, projectAggregated analyzer.ProjectAggregated) string {
	combined := projectAggregated.Combined
	byClass := projectAggregated.ByClass
	t := v.translator()

	out := &strings.Builder{}
	out.WriteString("\n")

	section(out, t.T("report.summary.section.maintainability"), func(body *strings.Builder) {
		if combined.MaintainabilityIndex.Counter > 0 {
			row(body, t.T("report.summary.maintainability_index"), fmt.Sprintf("%.0f  (%s)",
				combined.MaintainabilityIndex.Avg, maintainabilityLabel(t, combined.MaintainabilityIndex.Avg)))
		}
		metric(body, t.T("report.summary.without_comments"), combined.MaintainabilityIndexWithoutComments)
		metric(body, t.T("report.summary.comment_weight"), combined.MaintainabilityCommentWeight)

		nbHardToMaintain, nbMeasuredClasses := countClassesToRefactor(files)
		if nbMeasuredClasses > 0 {
			row(body, t.T("report.summary.classes_below_threshold", map[string]any{"threshold": maintainabilityRefactorThreshold}),
				t.T("report.summary.classes_below_value", map[string]any{"below": nbHardToMaintain, "total": nbMeasuredClasses}))
		}
	})

	section(out, t.T("report.summary.section.bug_probability"), func(body *strings.Builder) {
		if combined.HalsteadBugs.Counter > 0 {
			row(body, t.T("report.summary.estimated_bugs"), decimal(combined.HalsteadBugs.Sum))
		}
		metric(body, t.T("report.summary.per_class"), combined.HalsteadBugs)
		metric(body, t.T("report.summary.volume"), combined.HalsteadVolume)
		metric(body, t.T("report.summary.difficulty"), combined.HalsteadDifficulty)
		metric(body, t.T("report.summary.effort"), combined.HalsteadEffort)
		if combined.HalsteadTime.Counter > 0 {
			// Halstead time is expressed in seconds, which says nothing at this
			// scale.
			row(body, t.T("report.summary.estimated_time"), t.T("report.summary.estimated_time_value", map[string]any{
				"hours": fmt.Sprintf("%.1f", combined.HalsteadTime.Sum/3600),
			}))
		}
	})

	section(out, t.T("report.summary.section.coupling"), func(body *strings.Builder) {
		metric(body, t.T("report.summary.efferent_coupling"), combined.EfferentCoupling)
		metric(body, t.T("report.summary.afferent_coupling"), combined.AfferentCoupling)
		// Instability is derived from the coupling sums, so it carries no
		// counter of its own: it is known when both sides of the coupling are.
		// Go imports packages, for one, and no class has a known user there.
		if combined.EfferentCoupling.Counter > 0 && combined.AfferentCoupling.Counter > 0 {
			row(body, t.T("report.summary.instability_avg"), decimal(combined.Instability.Avg))
		}
		metric(body, t.T("report.summary.lcom4"), byClass.Lcom4PerClass)
		if combined.Community != nil && combined.Community.CommunitiesCount > 0 {
			unit := t.T("report.summary.unit.classes")
			if combined.Community.Granularity == analyzer.GranularityNamespace {
				unit = t.T("report.summary.unit.packages")
			}
			row(body, t.T("report.summary.communities_detected"), integer(combined.Community.CommunitiesCount))
			row(body, t.T("report.summary.largest_community"), t.T("report.summary.size_value", map[string]any{
				"size": combined.Community.MaxSize,
				"unit": unit,
			}))
			row(body, t.T("report.summary.dependencies_inside"), fmt.Sprintf("%d%%", int(combined.Community.InternalShare*100+0.5)))
			if n := len(combined.Community.Cycles); n > 0 {
				row(body, t.T("report.summary.community_cycles"), integer(n))
			}
			if combined.Community.HistoryAvailable && combined.Community.HistoryCommits > 0 {
				row(body, t.T("report.summary.community_history"), fmt.Sprintf("%d%%", int(combined.Community.HistoryAgreement*100+0.5)))
			}
		}
	})

	section(out, t.T("report.summary.section.complexity"), func(body *strings.Builder) {
		if combined.CyclomaticComplexity.Counter > 0 {
			row(body, t.T("report.summary.cyclomatic_total"), integer(int(combined.CyclomaticComplexity.Sum)))
		}
		metric(body, t.T("report.summary.per_class_avg"), combined.CyclomaticComplexityPerClass)
		metric(body, t.T("report.summary.per_method_avg"), combined.CyclomaticComplexityPerMethod)
	})

	section(out, t.T("report.summary.section.size"), func(body *strings.Builder) {
		// Production and test lines are two labelled rows next to each other, so
		// that the split is read off the labels rather than explained in a note,
		// and so that the two add up to what a line counter reports for the same
		// directory. Everything else in this report describes production code,
		// which is why only the lines of the test files appear at all.
		row(body, t.T("report.summary.files"), integer(combined.NbFiles))
		row(body, t.T("report.summary.production"), integer(combined.NbFiles-combined.NbTestFiles))
		row(body, t.T("report.summary.test"), integer(combined.NbTestFiles))
		total(body, t.T("report.summary.production_loc"), combined.Loc)
		total(body, t.T("report.summary.comment_lines"), combined.Cloc)
		total(body, t.T("report.summary.logical_lines"), combined.Lloc)
		total(body, t.T("report.summary.test_loc"), combined.TestLoc)
		row(body, t.T("report.summary.classes"), integer(byClass.NbClasses))
		row(body, t.T("report.summary.methods"), integer(combined.NbMethods))
		row(body, t.T("report.summary.functions"), integer(combined.NbFunctions))
		metric(body, t.T("report.summary.loc_per_class"), combined.LocPerClass)
		metric(body, t.T("report.summary.loc_per_method"), combined.LocPerMethod)
		metric(body, t.T("report.summary.methods_per_class"), byClass.MethodsPerClass)
	})

	renderLanguages(out, projectAggregated, t)
	renderTestQuality(out, combined, t)
	renderRisks(out, files, t)
	renderLint(out, projectAggregated, t)

	out.WriteString("\n")

	return out.String()
}

// renderLanguages lists one line per language. It is skipped on a single
// language project, where it would only repeat the totals above.
func renderLanguages(out *strings.Builder, projectAggregated analyzer.ProjectAggregated, t *i18n.Translator) {
	if len(projectAggregated.ByProgrammingLanguage) < 2 {
		return
	}

	names := make([]string, 0, len(projectAggregated.ByProgrammingLanguage))
	for name := range projectAggregated.ByProgrammingLanguage {
		names = append(names, name)
	}
	// Biggest language first, so the main one is at the top.
	sort.Slice(names, func(i, j int) bool {
		return projectAggregated.ByProgrammingLanguage[names[i]].Loc.Sum >
			projectAggregated.ByProgrammingLanguage[names[j]].Loc.Sum
	})

	section(out, t.T("report.summary.section.languages"), func(body *strings.Builder) {
		for _, name := range names {
			language := projectAggregated.ByProgrammingLanguage[name]
			row(body, name, t.T("report.summary.language_row", map[string]any{
				"loc": integer(int(language.Loc.Sum)),
				"mi":  fmt.Sprintf("%.0f", language.MaintainabilityIndex.Avg),
				"cc":  fmt.Sprintf("%.1f", language.CyclomaticComplexityPerMethod.Avg),
			}))
		}
	})
}

func renderTestQuality(out *strings.Builder, combined analyzer.Aggregated, t *i18n.Translator) {
	quality := combined.TestQuality
	if quality == nil || quality.NbTestFiles == 0 {
		return
	}

	section(out, t.T("report.summary.section.tests"), func(body *strings.Builder) {
		row(body, t.T("report.summary.tests.covered"), t.T("report.summary.tests.covered_value", map[string]any{
			"pct":    fmt.Sprintf("%.1f%%", quality.TraceabilityPct),
			"tested": quality.NbTestedClasses,
			"prod":   quality.NbProdClasses,
		}))
		row(body, t.T("report.summary.tests.isolation_score"), t.T("report.summary.tests.isolation_value", map[string]any{
			"score": fmt.Sprintf("%.0f", quality.GlobalIsolationScore),
			"label": localizeIsolationLabel(t, quality.IsolationLabel),
		}))
		row(body, t.T("report.summary.tests.god_tests"), integer(len(quality.GodTests)))
		row(body, t.T("report.summary.tests.orphan_classes"), integer(len(quality.OrphanClasses)))
	})
}

// renderRisks lists the hotspots: the files combining a poor maintainability
// with a high change frequency, which is where refactoring pays off most.
func renderRisks(out *strings.Builder, files []*pb.File, t *i18n.Translator) {
	riskiest := make([]*pb.File, 0, len(files))
	for _, file := range files {
		if file == nil || file.IsTest || file.Stmts == nil || file.Stmts.Analyze == nil || file.Stmts.Analyze.Risk == nil {
			continue
		}
		if file.Stmts.Analyze.Risk.Score <= 0 {
			continue
		}
		riskiest = append(riskiest, file)
	}

	if len(riskiest) == 0 {
		return
	}

	sort.Slice(riskiest, func(i, j int) bool {
		return riskiest[i].Stmts.Analyze.Risk.Score > riskiest[j].Stmts.Analyze.Risk.Score
	})

	// The score is a rank: most files changed at all score above 0, so only
	// the ones past the hotspot threshold are counted as at risk.
	hotspots := 0
	for _, file := range riskiest {
		if file.Stmts.Analyze.Risk.Score >= analyzer.RiskHotspot {
			hotspots++
		}
	}
	if len(riskiest) > nbTopRisks {
		riskiest = riskiest[:nbTopRisks]
	}

	section(out, t.N("report.summary.hotspots_title", hotspots, map[string]any{
		"shown":     len(riskiest),
		"threshold": fmt.Sprintf("%.2f", analyzer.RiskHotspot),
	}), func(body *strings.Builder) {
		for _, file := range riskiest {
			details := []string{}
			if index, ok := fileMaintainabilityIndex(file); ok {
				details = append(details, t.T("report.summary.hotspot_mi", map[string]any{"mi": fmt.Sprintf("%.0f", index)}))
			}
			if file.Commits != nil {
				details = append(details, t.N("report.summary.hotspot_commits", len(file.Commits.Commits), map[string]any{
					"n": len(file.Commits.Commits),
				}))
			}

			line := fmt.Sprintf("  %.2f  %s", file.Stmts.Analyze.Risk.Score, filePath(file))
			if len(details) > 0 {
				line += "  (" + strings.Join(details, ", ") + ")"
			}
			fmt.Fprintln(body, line)
		}
	})
}

func renderLint(out *strings.Builder, projectAggregated analyzer.ProjectAggregated, t *i18n.Translator) {
	if projectAggregated.Evaluation == nil {
		return
	}

	section(out, t.T("report.summary.section.lint"), func(body *strings.Builder) {
		if projectAggregated.Evaluation.Succeeded {
			body.WriteString("  ✅ " + t.T("report.summary.lint.ok") + "\n")
			return
		}
		body.WriteString("  ❌ " + t.T("report.summary.lint.fail") + "\n")
	})
}

// filePath prefers the path relative to the analyzed sources: an absolute path
// pushes the interesting part of the line out of the terminal.
func filePath(file *pb.File) string {
	if file.ShortPath != "" {
		return file.ShortPath
	}
	return file.Path
}

// fileMaintainabilityIndex returns the maintainability index of a file, taken
// from its first class for object-oriented code. It reports false when the file
// carries no index at all, so the caller can leave the detail out instead of
// printing a misleading zero.
func fileMaintainabilityIndex(file *pb.File) (float64, bool) {
	if file.Stmts != nil && file.Stmts.Analyze != nil && file.Stmts.Analyze.Maintainability != nil &&
		file.Stmts.Analyze.Maintainability.MaintainabilityIndex != nil {
		return *file.Stmts.Analyze.Maintainability.MaintainabilityIndex, true
	}

	for _, class := range engine.GetClassesInFile(file) {
		if class.Stmts == nil || class.Stmts.Analyze == nil || class.Stmts.Analyze.Maintainability == nil ||
			class.Stmts.Analyze.Maintainability.MaintainabilityIndex == nil {
			continue
		}
		return *class.Stmts.Analyze.Maintainability.MaintainabilityIndex, true
	}

	return 0, false
}

// countClassesToRefactor returns how many classes fall below the refactoring
// threshold, and how many classes carry a maintainability index at all. Test
// files are left out, like everywhere else in the aggregates: they are not the
// production code being measured.
func countClassesToRefactor(files []*pb.File) (int, int) {
	below, total := 0, 0
	for _, file := range files {
		if file == nil || file.IsTest {
			continue
		}
		for _, class := range engine.GetClassesInFile(file) {
			if class.Stmts == nil || class.Stmts.Analyze == nil || class.Stmts.Analyze.Maintainability == nil ||
				class.Stmts.Analyze.Maintainability.MaintainabilityIndex == nil {
				continue
			}
			total++
			if *class.Stmts.Analyze.Maintainability.MaintainabilityIndex < maintainabilityRefactorThreshold {
				below++
			}
		}
	}
	return below, total
}

// maintainabilityLabel translates the index into the wording used across the
// documentation and the HTML report.
func maintainabilityLabel(t *i18n.Translator, index float64) string {
	switch {
	case index > 85:
		return t.T("report.summary.mi.easy")
	case index > 65:
		return t.T("report.summary.mi.moderate")
	default:
		return t.T("report.summary.mi.hard")
	}
}

// localizeIsolationLabel translates the stable English label carried by the
// analysis into the report language.
func localizeIsolationLabel(t *i18n.Translator, label string) string {
	switch label {
	case "Isolated":
		return t.T("report.summary.isolation.isolated")
	case "Semi-isolated":
		return t.T("report.summary.isolation.semi_isolated")
	case "Coupled":
		return t.T("report.summary.isolation.coupled")
	default:
		return label
	}
}

// section writes a titled block. The title only appears when the block has
// something to say: a project analyzed without git, without a dependency graph
// or in a language carrying no coupling gets a shorter summary rather than a
// list of empty headers.
func section(out *strings.Builder, title string, build func(body *strings.Builder)) {
	body := &strings.Builder{}
	build(body)
	if body.Len() == 0 {
		return
	}

	style := lipgloss.NewStyle().Foreground(lipgloss.Color("#00FFFF")).Bold(true)
	fmt.Fprintf(out, "\n%s\n", style.Render(title))
	out.WriteString(body.String())
}

// metric writes one aggregate, and writes nothing at all when the analysis
// never fed it: a counter of zero means no measurement was taken, and printing
// an average of zero would read as a result rather than as a gap. The maximum
// is only shown when the aggregation actually tracked one.
func metric(out *strings.Builder, label string, result analyzer.AggregateResult) {
	if result.Counter == 0 {
		return
	}

	if result.Max > result.Avg {
		row(out, label+" (avg / max)", decimal(result.Avg)+" / "+decimal(result.Max))
		return
	}

	row(out, label+" (avg)", decimal(result.Avg))
}

// total writes the sum of an aggregate, and nothing when it was never fed.
func total(out *strings.Builder, label string, result analyzer.AggregateResult) {
	if result.Counter == 0 {
		return
	}

	row(out, label, integer(int(result.Sum)))
}

// row prints a label and its value. The label is padded so the values line up
// in a column, and the value is left as-is so it stays easy to grep. Padding
// uses the terminal display width so labels with CJK characters still align.
func row(out *strings.Builder, label string, value string) {
	const labelWidth = 34
	padding := labelWidth - lipgloss.Width(label)
	if padding < 0 {
		padding = 0
	}
	fmt.Fprintf(out, "  %s%s %s\n", label, strings.Repeat(" ", padding), value)
}

func decimal(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

func integer(value int) string {
	return strconv.Itoa(value)
}
