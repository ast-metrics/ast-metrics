package analyzer

import (
	"fmt"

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

// IsRefactoringHotspot requires repeated changes so a single initial
// commit cannot turn a new project into a refactoring recommendation.
func IsRefactoringHotspot(file *pb.File) bool {
	return !file.GetIsTest() && len(file.GetCommits().GetCommits()) >= 3 &&
		file.GetStmts().GetAnalyze().GetRisk().GetScore() >= RiskHotspot
}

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

	churn := NewLayer("commits", LayerFile)
	cyclomatic := NewLayer("cyclomatic complexity", LayerFile)
	classComplexity := NewLayer("128 - maintainability index", LayerClass)
	classOf := map[string]*pb.StmtClass{}
	fileOfClass := map[string]string{}
	isTest := map[string]bool{}
	for _, file := range files {
		if file.Stmts == nil {
			file.Stmts = &pb.Stmts{}
		}
		if file.Stmts.Analyze == nil {
			file.Stmts.Analyze = &pb.Analyze{}
		}
		isTest[file.Path] = file.GetIsTest()
		churn.Set(file.Path, float64(commitsOf(file)))
		if c, ok := cyclomaticOf(file); ok {
			cyclomatic.Set(file.Path, c)
		}
		for i, class := range engine.GetClassesInFile(file) {
			if c, ok := classComplexityOf(class); ok {
				key := fmt.Sprintf("%s\x00%d", file.Path, i)
				classComplexity.Set(key, c)
				fileOfClass[key] = file.Path
				classOf[key] = class
			}
		}
	}
	// The tests are scored, but against the code they test: they take no
	// rank from it.
	notTest := func(path string) bool { return !isTest[path] }
	churn = churn.Rank(notTest)
	classRank := classComplexity.Rank(func(key string) bool { return notTest(fileOfClass[key]) })

	// A file declaring classes is as complex as its worst class; any other
	// file, as its cyclomatic complexity.
	complexity := classRank.Aggregate(LayerFile, func(key string) []string { return []string{fileOfClass[key]} }, AggregateMax)
	for path, rank := range cyclomatic.Rank(notTest).Values {
		if _, ok := complexity.Get(path); !ok {
			complexity.Set(path, rank)
		}
	}
	risk := Both("risk", churn, complexity)

	for _, file := range files {
		score, _ := risk.Get(file.Path)
		file.Stmts.Analyze.Risk = &pb.Risk{Score: score}
	}
	// Each class gets the score it would give its file alone.
	for key, class := range classOf {
		fileChurn, _ := churn.Get(fileOfClass[key])
		rank, _ := classRank.Get(key)
		class.Stmts.Analyze.Risk = &pb.Risk{Score: nearCorner(fileChurn, rank)}
	}

	// Build suggestions for Combined and per language
	build := func(agg Aggregated) []Suggestion {
		sugs := make([]Suggestion, 0)
		seen := make(map[string]bool)
		for _, f := range agg.ConcernedFiles {
			if f == nil || f.Stmts == nil || f.Stmts.Analyze == nil || f.Stmts.Analyze.Risk == nil {
				continue
			}
			if IsRefactoringHotspot(f) {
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
				if *f.Stmts.Analyze.Complexity.Cyclomatic > 50 && len(f.GetCommits().GetCommits()) >= 3 {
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
