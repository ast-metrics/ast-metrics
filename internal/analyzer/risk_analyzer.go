package analyzer

import (
	"math"
	"slices"

	"github.com/ast-metrics/ast-metrics/internal/analyzer/risk"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

type RiskAnalyzer struct {
	detectors []risk.Detector
}

func NewRiskAnalyzer() *RiskAnalyzer {
	return &RiskAnalyzer{detectors: []risk.Detector{
		&risk.TooManyGoClassesDetector{},
		&risk.TooBuggedDetector{},
		&risk.TooManyResponsibilityDetector{},
		&risk.TooManyEfferentCouplingDetector{},
	}}
}

// Detects risks for a single file using simple detectors.
// The returned items are not persisted in protobuf and are intended for reporting views.
func (v *RiskAnalyzer) DetectFileRisks(file *pb.File) []risk.RiskItem {
	items := make([]risk.RiskItem, 0)
	for _, d := range v.detectors {
		items = append(items, d.Detect(file)...)
	}
	return items
}

// RiskHotspot is the score from which a file is a hotspot. The score is one
// minus the distance to the corner where both ranks are 1, so 0.7 keeps the
// files within 0.3 of it: when churn and complexity weigh alike, both ranked
// 0.79 or more. On two independent ranks that is about 7% of the files changed
// this year (a quarter of a disc of radius 0.3); on jenkins it is 28 files of
// 175 changed, on drupal-core 55 of 558.
const RiskHotspot = 0.7

// Analyze scores every file by how far it sits from the corner where it is
// both the most changed and the most complex file of the project, the way
// churn-php does (https://github.com/bmitch/churn-php).
//
// The unit is the file, and the score stays in [0, 1]. Churn is the number of
// commits of the year touching the file. Complexity is, for a file declaring
// classes, the worst of its classes (128 minus the maintainability index), and
// for any other file its cyclomatic complexity. A file declaring classes is
// scored on its classes only, and each class gets its own score.
//
// Both axes are normalised by rank rather than by their maximum: one file
// changed a hundred times more than the others would otherwise push every
// other file to the origin of its axis. The ranks are taken among the files
// that are not tests, see rankOf.
func (v *RiskAnalyzer) Analyze(project ProjectAggregated) {
	files := project.Combined.ConcernedFiles

	commits := make([]float64, 0, len(files))
	cyclomatics := make([]float64, 0, len(files))
	classComplexities := make([]float64, 0, len(files))
	for _, file := range files {
		// The tests are scored, but against the code they test: they take no
		// rank from it.
		if file.GetIsTest() {
			continue
		}
		commits = append(commits, float64(commitsOf(file)))
		if c, ok := cyclomaticOf(file); ok {
			cyclomatics = append(cyclomatics, c)
		}
		for _, class := range engine.GetClassesInFile(file) {
			if c, ok := classComplexityOf(class); ok {
				classComplexities = append(classComplexities, c)
			}
		}
	}
	churnRank := rankOf(commits)
	cyclomaticRank := rankOf(cyclomatics)
	classRank := rankOf(classComplexities)

	for _, file := range files {
		if file.Stmts == nil {
			file.Stmts = &pb.Stmts{}
		}
		if file.Stmts.Analyze == nil {
			file.Stmts.Analyze = &pb.Analyze{}
		}
		churn := churnRank(float64(commitsOf(file)))

		score, scored := 0.0, false
		for _, class := range engine.GetClassesInFile(file) {
			complexity, ok := classComplexityOf(class)
			if !ok {
				continue
			}
			risk := v.GetRisk(churn, classRank(complexity))
			class.Stmts.Analyze.Risk = &pb.Risk{Score: risk}
			score, scored = max(score, risk), true
		}
		if !scored {
			if complexity, ok := cyclomaticOf(file); ok {
				score = v.GetRisk(churn, cyclomaticRank(complexity))
			}
		}
		file.Stmts.Analyze.Risk = &pb.Risk{Score: score}
	}

	// Build suggestions for Combined and per language
	build := func(agg Aggregated) []Suggestion {
		sugs := make([]Suggestion, 0)
		seen := make(map[string]bool)
		for _, f := range agg.ConcernedFiles {
			if f == nil || f.Stmts == nil || f.Stmts.Analyze == nil || f.Stmts.Analyze.Risk == nil {
				continue
			}
			risk := f.Stmts.Analyze.Risk.Score
			commits := 0
			if f.Commits != nil {
				commits = len(f.Commits.Commits)
			}
			// Suggest hotspots
			if risk >= RiskHotspot && commits >= 3 {
				msg := "Refactor hotspot: " + f.Path
				if !seen[msg] {
					sugs = append(sugs, Suggestion{
						Summary:             "Refactor hotspot",
						Location:            f.Path,
						Why:                 "High combined risk and frequent changes (>= 3 commits)",
						DetailedExplanation: "This file exhibits both complexity and change frequency. Focus refactoring on complex or frequently modified parts, add tests, and reduce cyclomatic complexity.",
					})
					seen[msg] = true
				}
			}
			// Suggest MI improvements per class
			for _, cls := range engine.GetClassesInFile(f) {
				if cls.Stmts == nil || cls.Stmts.Analyze == nil || cls.Stmts.Analyze.Maintainability == nil || cls.Stmts.Analyze.Maintainability.MaintainabilityIndex == nil {
					continue
				}
				if *cls.Stmts.Analyze.Maintainability.MaintainabilityIndex < 65 {
					name := cls.Name.GetQualified()
					msg := "Improve maintainability of " + name
					if !seen[msg] {
						sugs = append(sugs, Suggestion{
							Summary:             "Improve maintainability",
							Location:            name,
							Why:                 "Maintainability Index below 65",
							DetailedExplanation: "Refactor long methods, reduce nesting, and enhance cohesion. Consider splitting responsibilities and improving naming and tests.",
						})
						seen[msg] = true
					}
				}
			}
			// Suggest splitting when cyclomatic is high
			if f.Stmts.Analyze.Complexity != nil && f.Stmts.Analyze.Complexity.Cyclomatic != nil {
				if *f.Stmts.Analyze.Complexity.Cyclomatic > 50 && commits >= 3 {
					msg := "Split complex functions in " + f.Path
					if !seen[msg] {
						sugs = append(sugs, Suggestion{
							Summary:             "Split complex functions",
							Location:            f.Path,
							Why:                 "Cyclomatic complexity > 50 with frequent changes (>= 3 commits)",
							DetailedExplanation: "Identify the most complex functions and extract smaller, well-named functions. Aim to reduce decision points and increase readability.",
						})
						seen[msg] = true
					}
				}
			}
			if len(sugs) >= 10 {
				break
			}
		}
		return sugs
	}
	project.Combined.Suggestions = build(project.Combined)
	for lng, agg := range project.ByProgrammingLanguage {
		a := agg
		a.Suggestions = build(agg)
		project.ByProgrammingLanguage[lng] = a
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// GetRisk returns one minus the distance from (churn, complexity), both ranks
// in [0, 1], to the corner (1, 1), clamped to [0, 1]: 1 at the corner, 0 for
// every point at least 1 away from it.
func (v *RiskAnalyzer) GetRisk(churn, complexity float64) float64 {
	h, c := 1-clamp01(churn), 1-clamp01(complexity)
	risk := 1 - math.Sqrt(h*h+c*c)
	if math.IsNaN(risk) {
		return 0
	}
	return clamp01(risk)
}

// rankOf returns the rank of a value among the positive values, in (0, 1]:
// the share of them below it, plus half the share of them equal to it. Tied
// values take the middle of the ranks they share, so that the one commit most
// files received this year ranks as ordinary, not as the top of a list where
// it is the most common value. A unique largest value gets 1, and the rank
// does not depend on the order of the values.
//
// Zero is the absence of what is measured, and gets 0. It is also left out
// of the population: in a project where most files were not changed this
// year, a file changed once would otherwise rank above all of them.
func rankOf(values []float64) func(float64) float64 {
	sorted := make([]float64, 0, len(values))
	for _, v := range values {
		if v > 0 {
			sorted = append(sorted, v)
		}
	}
	slices.Sort(sorted)
	return func(x float64) float64 {
		if x <= 0 || len(sorted) == 0 {
			return 0
		}
		below, _ := slices.BinarySearch(sorted, x)
		notAbove, _ := slices.BinarySearchFunc(sorted, x, func(e, t float64) int {
			if e <= t {
				return -1
			}
			return 1
		})
		return (float64(below) + float64(notAbove-below+1)/2) / float64(len(sorted))
	}
}

func commitsOf(file *pb.File) int {
	if file == nil || file.Commits == nil {
		return 0
	}
	return len(file.Commits.Commits)
}

func cyclomaticOf(file *pb.File) (float64, bool) {
	if file == nil || file.Stmts == nil || file.Stmts.Analyze == nil || file.Stmts.Analyze.Complexity == nil || file.Stmts.Analyze.Complexity.Cyclomatic == nil {
		return 0, false
	}
	return float64(*file.Stmts.Analyze.Complexity.Cyclomatic), true
}

// classComplexityOf reads the complexity of a class off its maintainability
// index: 128 minus the index, the scale the risk has always used.
func classComplexityOf(class *pb.StmtClass) (float64, bool) {
	if class == nil || class.Stmts == nil || class.Stmts.Analyze == nil || class.Stmts.Analyze.Maintainability == nil || class.Stmts.Analyze.Maintainability.MaintainabilityIndex == nil {
		return 0, false
	}
	return 128 - *class.Stmts.Analyze.Maintainability.MaintainabilityIndex, true
}
