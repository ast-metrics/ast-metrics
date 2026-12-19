// Package review compares two analyzed versions of a project (base and head)
// and turns the difference into a small set of actionable findings, suitable
// for a pull request check. Unchanged debt is never reported.
package review

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// MethodologyVersion identifies the formulas and thresholds used to compute
// findings. It must be bumped whenever a threshold or a formula changes, so
// that users can distinguish a code evolution from a calculation evolution.
const MethodologyVersion = "1.3"

type Severity string

const (
	SeverityHigh   Severity = "high"
	SeverityMedium Severity = "medium"
	SeverityLow    Severity = "low"
)

type Kind string

const (
	KindRegression  Kind = "regression"
	KindImprovement Kind = "improvement"
)

// Finding is a single review conclusion, anchored to a file (and when
// possible a function) with an explanation and a suggested action.
type Finding struct {
	Kind       Kind     `json:"kind"`
	Severity   Severity `json:"severity"`
	Rule       string   `json:"rule"`
	File       string   `json:"file"`
	Line       int      `json:"line,omitempty"`
	Subject    string   `json:"subject,omitempty"`
	Message    string   `json:"message"`
	Suggestion string   `json:"suggestion,omitempty"`
	Before     float64  `json:"before"`
	After      float64  `json:"after"`
	CyclePath  []string `json:"cyclePath,omitempty"`
	// DecisionLine is the costliest branch among the lines the change wrote,
	// 0 when none stands out.
	DecisionLine int `json:"decisionLine,omitempty"`
}

type Summary struct {
	FilesChanged int `json:"filesChanged"`
	FilesAdded   int `json:"filesAdded"`
	FilesDeleted int `json:"filesDeleted"`
	High         int `json:"high"`
	Medium       int `json:"medium"`
	Low          int `json:"low"`
	Improvements int `json:"improvements"`
}

type Result struct {
	MethodologyVersion string    `json:"methodologyVersion"`
	BaseRef            string    `json:"baseRef"`
	BaseSha            string    `json:"baseSha,omitempty"`
	HeadSha            string    `json:"headSha,omitempty"`
	Summary            Summary   `json:"summary"`
	Regressions        []Finding `json:"regressions"`
	Improvements       []Finding `json:"improvements"`
	Gate               string    `json:"gate"`
	ParseErrors        []string  `json:"parseErrors,omitempty"`
	// Unreadable counts the files the parser read before the change and no
	// longer reads: the only parse errors the change can be held to.
	Unreadable int `json:"-"`
	// Footprint is what the change does to the communities of the code,
	// nil when they could not be read.
	Footprint *analyzer.CommunityFootprint `json:"footprint,omitempty"`

	// tests are the test files of the change, and longest the longest function
	// of each file it wrote: what orders the findings and where to start.
	tests   map[string]bool
	longest map[string]string
}

// Options gathers every threshold used by the review. Defaults are the
// methodology; changing them requires a MethodologyVersion bump.
type Options struct {
	// A function at or above this cyclomatic complexity is worth reporting
	ComplexityMedium int
	// A function at or above this cyclomatic complexity is a high issue
	ComplexityHigh int
	// A complexity increase of at least this much is a high issue
	ComplexityJumpHigh int
	// A smaller increase than this is a low issue, whatever the function had
	// before: the debt is not the doing of the change
	ComplexityJumpMedium int
	// Minimum drop of the maintainability index to report a file
	MaintainabilityDrop float64
	// Below this maintainability index a file is considered hard to maintain
	MaintainabilityLow float64
	// Below this maintainability index a file is considered critical
	MaintainabilityCritical float64
	// A drop of at least this much is a high issue in a file that was
	// critical already
	MaintainabilityDropHigh float64
	// Minimum increase of efferent coupling to report a file
	CouplingIncrease int
	// Minimum complexity decrease to report an improvement
	ImprovementComplexityDrop int
	// Minimum maintainability gain to report an improvement
	ImprovementMaintainabilityGain float64
	// Minimum increase of the Halstead estimated bugs to report a file
	BugsIncrease float64
	// Minimum decrease of the Halstead estimated bugs to report an improvement
	BugsDrop float64
}

func DefaultOptions() Options {
	return Options{
		ComplexityMedium:               10,
		ComplexityHigh:                 25,
		ComplexityJumpHigh:             10,
		ComplexityJumpMedium:           3,
		MaintainabilityDrop:            5,
		MaintainabilityLow:             85,
		MaintainabilityCritical:        65,
		MaintainabilityDropHigh:        10,
		CouplingIncrease:               3,
		ImprovementComplexityDrop:      3,
		ImprovementMaintainabilityGain: 5,
		BugsIncrease:                   0.1,
		BugsDrop:                       0.1,
	}
}

// Lines are the lines a change wrote, per file named from the root of the
// repository: the spans of lines, first and last included, and no span for
// a file written whole. A file the change did not write is not there.
type Lines map[string][][2]int

// touches tells whether the change wrote any line of a file between first
// and last. Nil Lines know nothing of the change, and a function whose
// place is unknown cannot be told apart: both are touched.
func (l Lines) touches(path string, first, last int) bool {
	if l == nil || first <= 0 {
		return true
	}
	spans, written := l[path]
	if !written {
		return false
	}
	if spans == nil {
		return true
	}
	if last < first {
		last = first
	}
	for _, span := range spans {
		if span[0] <= last && span[1] >= first {
			return true
		}
	}
	return false
}

// Compare analyzes the difference between head (current code) and base
// (target branch) and returns deterministic findings. headRoot and baseRoot
// are used to relativize file paths so both versions can be matched.
func Compare(headFiles []*pb.File, baseFiles []*pb.File, headRoot string, baseRoot string, opts Options) Result {
	return CompareChange(headFiles, baseFiles, headRoot, baseRoot, nil, opts)
}

// CompareChange is Compare told which lines the change wrote: a function
// the change did not write a line of is not judged, whatever its key says.
// Renaming a class, or moving a file, gives its functions a key the base
// does not know, and they would read as new.
func CompareChange(headFiles []*pb.File, baseFiles []*pb.File, headRoot string, baseRoot string, written Lines, opts Options) Result {
	result := Result{
		MethodologyVersion: MethodologyVersion,
		Regressions:        []Finding{},
		Improvements:       []Finding{},
		tests:              map[string]bool{},
		longest:            map[string]string{},
	}

	baseByPath := map[string]*pb.File{}
	for _, f := range baseFiles {
		baseByPath[relativize(f.Path, baseRoot)] = f
	}

	seen := map[string]bool{}
	for _, head := range headFiles {
		path := relativize(head.Path, headRoot)
		seen[path] = true
		base, exists := baseByPath[path]

		if exists && head.Checksum != "" && head.Checksum == base.Checksum {
			continue
		}
		if exists {
			result.Summary.FilesChanged++
		} else {
			result.Summary.FilesAdded++
		}
		result.tests[path] = head.IsTest
		result.longest[path] = longestFunction(head)

		// A grammar lags behind its language, so an error can sit in valid
		// code. When the base had one too, both trees were recovered the same
		// way and compare as usual. When the change brought it, functions can
		// seem to have vanished or become simpler: nothing is compared.
		if len(head.Errors) > 0 && (!exists || len(base.Errors) == 0) {
			result.ParseErrors = append(result.ParseErrors, path)
			if exists {
				result.Unreadable++
				continue
			}
		}
		if !exists {
			result.Regressions = append(result.Regressions, findingsForNewFile(head, path, written, opts)...)
			continue
		}

		regressions, improvements := findingsForModifiedFile(head, base, path, written, opts)
		result.Regressions = append(result.Regressions, regressions...)
		result.Improvements = append(result.Improvements, improvements...)
	}

	for _, base := range baseFiles {
		if !seen[relativize(base.Path, baseRoot)] {
			result.Summary.FilesDeleted++
		}
	}

	sort.Strings(result.ParseErrors)
	result.AppendFindings(nil)
	return result
}

// AppendFindings merges extra findings (e.g. lint diff) into the result and
// recomputes counters, keeping the output deterministic.
func (r *Result) AppendFindings(findings []Finding) {
	for _, f := range findings {
		if f.Kind == KindImprovement {
			r.Improvements = append(r.Improvements, f)
		} else {
			r.Regressions = append(r.Regressions, f)
		}
	}
	for i := range r.Regressions {
		f := &r.Regressions[i]
		if f.Rule == "maintainability-regression" || f.Rule == "new-violation:maintainability" {
			if name := r.longest[f.File]; name != "" {
				f.Suggestion = "Start with " + name + ", the longest function in this file."
			}
		}
	}
	r.sortFindings(r.Regressions)
	r.sortFindings(r.Improvements)
	r.Summary.High = countBySeverity(r.Regressions, SeverityHigh)
	r.Summary.Medium = countBySeverity(r.Regressions, SeverityMedium)
	r.Summary.Low = countBySeverity(r.Regressions, SeverityLow)
	r.Summary.Improvements = len(r.Improvements)
}

// HasRegressionAtLeast reports whether at least one regression has the given
// severity or a more severe one.
func (r *Result) HasRegressionAtLeast(level Severity) bool {
	rank := severityRank(level)
	for _, f := range r.Regressions {
		if severityRank(f.Severity) >= rank {
			return true
		}
	}
	return false
}

func findingsForNewFile(head *pb.File, path string, written Lines, opts Options) []Finding {
	findings := []Finding{}
	for key, fn := range collectFunctions(head) {
		if !written.touches(path, lineOf(fn), endLineOf(fn)) {
			continue
		}
		ccn := cyclomaticOf(fn)
		if ccn < int32(opts.ComplexityMedium) {
			continue
		}
		severity := SeverityMedium
		if ccn >= int32(opts.ComplexityHigh) {
			severity = SeverityHigh
		}
		findings = append(findings, Finding{
			Kind:       KindRegression,
			Severity:   severity,
			Rule:       "new-complex-function",
			File:       path,
			Line:       lineOf(fn),
			Subject:    key,
			Message:    fmt.Sprintf("New function with cyclomatic complexity %d (threshold: %d)", ccn, opts.ComplexityMedium),
			Suggestion: "Extract smaller, well-named functions to reduce decision points",
			Before:     0,
			After:      float64(ccn),
		})
	}
	return findings
}

func findingsForModifiedFile(head *pb.File, base *pb.File, path string, written Lines, opts Options) ([]Finding, []Finding) {
	regressions := []Finding{}
	improvements := []Finding{}

	headFunctions := collectFunctions(head)
	baseFunctions := collectFunctions(base)

	for key, headFn := range headFunctions {
		if !written.touches(path, lineOf(headFn), endLineOf(headFn)) {
			continue
		}
		headCcn := cyclomaticOf(headFn)
		baseFn, existed := baseFunctions[key]

		if !existed {
			if headCcn >= int32(opts.ComplexityMedium) {
				severity := SeverityMedium
				if headCcn >= int32(opts.ComplexityHigh) {
					severity = SeverityHigh
				}
				regressions = append(regressions, Finding{
					Kind:       KindRegression,
					Severity:   severity,
					Rule:       "new-complex-function",
					File:       path,
					Line:       lineOf(headFn),
					Subject:    key,
					Message:    fmt.Sprintf("New function with cyclomatic complexity %d (threshold: %d)", headCcn, opts.ComplexityMedium),
					Suggestion: "Extract smaller, well-named functions to reduce decision points",
					Before:     0,
					After:      float64(headCcn),
				})
			}
			continue
		}

		baseCcn := cyclomaticOf(baseFn)
		if headCcn > baseCcn && headCcn >= int32(opts.ComplexityMedium) {
			severity := SeverityMedium
			jump := int(headCcn - baseCcn)
			crossed := baseCcn < int32(opts.ComplexityHigh) && headCcn >= int32(opts.ComplexityHigh)
			switch {
			case jump < opts.ComplexityJumpMedium:
				severity = SeverityLow
			case jump >= opts.ComplexityJumpHigh || crossed:
				severity = SeverityHigh
			}
			regressions = append(regressions, Finding{
				Kind:       KindRegression,
				Severity:   severity,
				Rule:       "complexity-regression",
				File:       path,
				Line:       lineOf(headFn),
				Subject:    key,
				Message:    fmt.Sprintf("Cyclomatic complexity: %d -> %d (threshold: %d)", baseCcn, headCcn, opts.ComplexityMedium),
				Suggestion: "Extract smaller, well-named functions to reduce decision points",
				Before:     float64(baseCcn),
				After:      float64(headCcn),
			})
		}
		if int(baseCcn-headCcn) >= opts.ImprovementComplexityDrop {
			improvements = append(improvements, Finding{
				Kind:     KindImprovement,
				Severity: SeverityLow,
				Rule:     "complexity-improvement",
				File:     path,
				Line:     lineOf(headFn),
				Subject:  key,
				Message:  fmt.Sprintf("Cyclomatic complexity: %d -> %d", baseCcn, headCcn),
				Before:   float64(baseCcn),
				After:    float64(headCcn),
			})
		}
	}

	// Maintainability index, at file level
	headMi, headOk := maintainabilityOf(head)
	baseMi, baseOk := maintainabilityOf(base)
	if headOk && baseOk {
		drop := baseMi - headMi
		if drop >= opts.MaintainabilityDrop && headMi < opts.MaintainabilityLow {
			severity := SeverityMedium
			if headMi < opts.MaintainabilityCritical && (baseMi >= opts.MaintainabilityCritical || drop >= opts.MaintainabilityDropHigh) {
				severity = SeverityHigh
			}
			regressions = append(regressions, Finding{
				Kind:     KindRegression,
				Severity: severity,
				Rule:     "maintainability-regression",
				File:     path,
				Message:  fmt.Sprintf("Maintainability index: %.0f -> %.0f (below %.0f is hard to maintain)", baseMi, headMi, opts.MaintainabilityLow),
				Before:   baseMi,
				After:    headMi,
			})
		}
		if headMi-baseMi >= opts.ImprovementMaintainabilityGain && baseMi < opts.MaintainabilityLow {
			improvements = append(improvements, Finding{
				Kind:     KindImprovement,
				Severity: SeverityLow,
				Rule:     "maintainability-improvement",
				File:     path,
				Message:  fmt.Sprintf("Maintainability index: %.0f -> %.0f", baseMi, headMi),
				Before:   baseMi,
				After:    headMi,
			})
		}
	}

	// Efferent coupling, at file level
	headCoupling, headHasCoupling := efferentOf(head)
	baseCoupling, baseHasCoupling := efferentOf(base)
	if headHasCoupling && baseHasCoupling && int(headCoupling-baseCoupling) >= opts.CouplingIncrease {
		regressions = append(regressions, Finding{
			Kind:       KindRegression,
			Severity:   SeverityMedium,
			Rule:       "coupling-regression",
			File:       path,
			Message:    fmt.Sprintf("Efferent coupling: %d -> %d", baseCoupling, headCoupling),
			Suggestion: "Review the new outgoing dependencies; consider inverting or removing them",
			Before:     float64(baseCoupling),
			After:      float64(headCoupling),
		})
	}

	// Halstead estimated bugs, at file level
	headBugs, headHasBugs := bugsOf(head)
	baseBugs, baseHasBugs := bugsOf(base)
	if headHasBugs && baseHasBugs {
		if headBugs-baseBugs >= opts.BugsIncrease {
			regressions = append(regressions, Finding{
				Kind:       KindRegression,
				Severity:   SeverityLow,
				Rule:       "bugs-regression",
				File:       path,
				Message:    fmt.Sprintf("Halstead defect estimate: %.2f -> %.2f", baseBugs, headBugs),
				Suggestion: "This estimate is code volume divided by 3,000. Check for duplicated logic.",
				Before:     baseBugs,
				After:      headBugs,
			})
		}
		if baseBugs-headBugs >= opts.BugsDrop {
			improvements = append(improvements, Finding{
				Kind:     KindImprovement,
				Severity: SeverityLow,
				Rule:     "bugs-improvement",
				File:     path,
				Message:  fmt.Sprintf("Halstead defect estimate: %.2f -> %.2f", baseBugs, headBugs),
				Before:   baseBugs,
				After:    headBugs,
			})
		}
	}

	return regressions, improvements
}

// collectFunctions returns every function and method of a file, indexed by a
// stable key (Class::method or function name). Some engines expose class
// methods both inside the class and at file or namespace level; methods are
// therefore collected first, and top-level duplicates are skipped by identity
// (name and start line).
func collectFunctions(file *pb.File) map[string]*pb.StmtFunction {
	functions := map[string]*pb.StmtFunction{}
	if file == nil || file.Stmts == nil {
		return functions
	}
	seen := map[string]bool{}

	identity := func(fn *pb.StmtFunction) string {
		return fmt.Sprintf("%s@%d", nameOf(fn.Name), lineOf(fn))
	}
	add := func(fn *pb.StmtFunction, key string) {
		if fn == nil || fn.Name == nil || key == "" {
			return
		}
		id := identity(fn)
		if seen[id] {
			return
		}
		seen[id] = true
		functions[key] = fn
	}

	var walkClasses func(stmts *pb.Stmts)
	walkClasses = func(stmts *pb.Stmts) {
		if stmts == nil {
			return
		}
		for _, class := range stmts.StmtClass {
			if class == nil || class.Stmts == nil {
				continue
			}
			className := nameOf(class.Name)
			for _, fn := range class.Stmts.StmtFunction {
				if fn == nil || fn.Name == nil {
					continue
				}
				key := nameOf(fn.Name)
				if className != "" {
					key = className + "::" + key
				}
				add(fn, key)
			}
		}
		for _, ns := range stmts.StmtNamespace {
			if ns != nil {
				walkClasses(ns.Stmts)
			}
		}
	}
	walkTopLevel := func(stmts *pb.Stmts) {
		if stmts == nil {
			return
		}
		for _, fn := range stmts.StmtFunction {
			if fn == nil || fn.Name == nil {
				continue
			}
			add(fn, nameOf(fn.Name))
		}
	}

	// Class methods first, so they win with their qualified key
	walkClasses(file.Stmts)
	walkTopLevel(file.Stmts)
	for _, ns := range file.Stmts.StmtNamespace {
		if ns != nil {
			walkTopLevel(ns.Stmts)
		}
	}
	return functions
}

func nameOf(name *pb.Name) string {
	if name == nil {
		return ""
	}
	if name.Short != "" {
		return name.Short
	}
	return name.Qualified
}

func cyclomaticOf(fn *pb.StmtFunction) int32 {
	if fn == nil || fn.Stmts == nil || fn.Stmts.Analyze == nil || fn.Stmts.Analyze.Complexity == nil || fn.Stmts.Analyze.Complexity.Cyclomatic == nil {
		return 0
	}
	return *fn.Stmts.Analyze.Complexity.Cyclomatic
}

func lineOf(fn *pb.StmtFunction) int {
	if fn == nil || fn.Location == nil {
		return 0
	}
	return int(fn.Location.StartLine)
}

func endLineOf(fn *pb.StmtFunction) int {
	if fn == nil || fn.Location == nil {
		return 0
	}
	return int(fn.Location.EndLine)
}

func maintainabilityOf(file *pb.File) (float64, bool) {
	if file == nil || file.Stmts == nil || file.Stmts.Analyze == nil || file.Stmts.Analyze.Maintainability == nil || file.Stmts.Analyze.Maintainability.MaintainabilityIndex == nil {
		return 0, false
	}
	mi := *file.Stmts.Analyze.Maintainability.MaintainabilityIndex
	// NaN guard
	if mi != mi {
		return 0, false
	}
	return mi, true
}

func efferentOf(file *pb.File) (int32, bool) {
	if file == nil || file.Stmts == nil || file.Stmts.Analyze == nil || file.Stmts.Analyze.Coupling == nil {
		return 0, false
	}
	return file.Stmts.Analyze.Coupling.Efferent, true
}

func bugsOf(file *pb.File) (float64, bool) {
	if file == nil || file.Stmts == nil || file.Stmts.Analyze == nil || file.Stmts.Analyze.Volume == nil || file.Stmts.Analyze.Volume.HalsteadBugs == nil {
		return 0, false
	}
	return *file.Stmts.Analyze.Volume.HalsteadBugs, true
}

// relativize names a file the way git does, from the root of the repository and
// with slashes on every system.
func relativize(path string, root string) string {
	if root == "" {
		return path
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return path
	}
	return filepath.ToSlash(rel)
}

func severityRank(s Severity) int {
	switch s {
	case SeverityHigh:
		return 3
	case SeverityMedium:
		return 2
	case SeverityLow:
		return 1
	}
	return 0
}

// weight compares findings of one severity by how much the change worsened
// the code, 1 being what makes a high issue of each metric.
func (f Finding) weight() float64 {
	change := math.Abs(f.After - f.Before)
	switch f.Rule {
	case "architecture.cycle":
		return math.Inf(1)
	case "new-complex-function", "complexity-regression", "complexity-improvement",
		"maintainability-regression", "maintainability-improvement", "coupling-regression":
		return change / 10
	case "bugs-regression", "bugs-improvement":
		return change
	}
	return 0
}

// sortFindings puts first what the change worsened most, production code
// before tests.
func (r *Result) sortFindings(findings []Finding) {
	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if severityRank(a.Severity) != severityRank(b.Severity) {
			return severityRank(a.Severity) > severityRank(b.Severity)
		}
		if r.tests[a.File] != r.tests[b.File] {
			return r.tests[b.File]
		}
		if a.weight() != b.weight() {
			return a.weight() > b.weight()
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Subject != b.Subject {
			return a.Subject < b.Subject
		}
		return a.Rule < b.Rule
	})
}

// longestFunction names the longest function of a file, with its place, and
// nothing when all are short.
func longestFunction(file *pb.File) string {
	best, size, line := "", 0, 0
	for key, fn := range collectFunctions(file) {
		lines := endLineOf(fn) - lineOf(fn) + 1
		if lineOf(fn) > 0 && (lines > size || lines == size && lineOf(fn) < line) {
			best, size, line = key, lines, lineOf(fn)
		}
	}
	// Splitting a short function would not lift the index of its file.
	if size < 40 {
		return ""
	}
	return fmt.Sprintf("%s (line %d, %d lines)", best, line, size)
}

func countBySeverity(findings []Finding, s Severity) int {
	count := 0
	for _, f := range findings {
		if f.Severity == s {
			count++
		}
	}
	return count
}

// CollectFunctions exposes the function index used by the review, so other
// change-oriented tools match base and head functions the same way.
func CollectFunctions(file *pb.File) map[string]*pb.StmtFunction {
	return collectFunctions(file)
}
