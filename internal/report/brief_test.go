package report

import (
	"strings"
	"testing"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/analyzer/requirement"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

func TestBriefPriorities(t *testing.T) {
	project := aggregatedForTest()
	project.Combined.Community.Actions = []analyzer.CommunityAction{
		{Title: "Cut A → B", Gain: "Breaks a cycle"}, {Title: "Move C"}, {Title: "Move D"},
	}
	project.Combined.TestQuality.GodTests[0].SUTFanOut = 7
	project.Evaluation = &requirement.EvaluationResult{Succeeded: false}
	test := fileWithRisk("ignored_test.go", 1, 50, 8)
	test.IsTest = true
	files := []*pb.File{nil, test, fileWithRisk("new.go", 1, 50, 1),
		fileWithRisk("z.go", .8, 50, 4), fileWithRisk("best.go", .8, 50, 3)}
	got := Brief(files, project, 250*time.Millisecond)
	for _, want := range []string{"3 files", "1650 lines (450 test)", "250ms", "71 (moderate)", "ast-metrics lint",
		"1. Communities · Cut A → B — Breaks a cycle", "2. Review best.go", "3. Check the scope of a_test.go (7 structures referenced)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, unwanted := range []string{"Move C", "Move D", "ignored_test.go", "new.go", "z.go"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in %s", unwanted, got)
		}
	}
}

func TestBriefDoesNotInventPriorities(t *testing.T) {
	for _, n := range []int{0, 1} {
		project := analyzer.ProjectAggregated{Combined: analyzer.Aggregated{NbFiles: n}}
		got := Brief([]*pb.File{fileWithRisk("low.go", .69, 60, 10)}, project, time.Second)
		if strings.Contains(got, "Where to start") || strings.Contains(got, "Maintainability") || strings.Contains(got, "No source files") != (n == 0) {
			t.Fatal(got)
		}
	}
}
