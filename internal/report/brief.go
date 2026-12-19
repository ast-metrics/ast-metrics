package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// Brief summarizes the current run without recalculating metrics. Lint stays
// visible even when the three recommendations are already spoken for.
func Brief(files []*pb.File, project analyzer.ProjectAggregated, elapsed time.Duration) string {
	c := project.Combined
	var out strings.Builder
	fmt.Fprintf(&out, "\nAST Metrics  ·  %d file%s", c.NbFiles, pluralS(c.NbFiles))
	if c.Loc.Counter+c.TestLoc.Counter > 0 {
		fmt.Fprintf(&out, "  ·  %.0f lines (%.0f test)", c.Loc.Sum+c.TestLoc.Sum, c.TestLoc.Sum)
	}
	fmt.Fprintf(&out, "  ·  %s\n", elapsed.Round(time.Millisecond))
	if c.NbFiles == 0 {
		out.WriteString("No source files analyzed. Check your paths, extensions and exclusions.\n")
	}
	if mi := c.MaintainabilityIndex; mi.Counter > 0 {
		row(&out, "Maintainability index", fmt.Sprintf("%.0f (%s)", mi.Avg, maintainabilityLabel(mi.Avg)))
	}
	if cc := c.CyclomaticComplexityPerMethod; cc.Counter > 0 {
		row(&out, "Complexity per method", fmt.Sprintf("%.1f average, %.0f max", cc.Avg, cc.Max))
	}
	renderLint(&out, project)

	var actions []string
	if cm := c.Community; cm != nil {
		for _, action := range cm.Actions {
			title := "Communities · " + action.Title
			if action.Gain != "" {
				title += " — " + action.Gain
			}
			actions = append(actions, title)
		}
	}
	var priorities []string
	if len(actions) > 0 {
		priorities = append(priorities, actions[0])
		actions = actions[1:]
	}
	if hotspot := topHotspot(files); hotspot != nil {
		priorities = append(priorities, fmt.Sprintf("Review %s (%d commits, risk %.2f)", filePath(hotspot), len(hotspot.Commits.Commits), hotspot.Stmts.Analyze.Risk.Score))
	}
	if q := c.TestQuality; q != nil && len(q.GodTests) > 0 {
		test := q.GodTests[0]
		path := test.ShortPath
		if path == "" {
			path = test.FilePath
		}
		priorities = append(priorities, fmt.Sprintf("Check the scope of %s (%d structures referenced)", path, test.SUTFanOut))
	}
	priorities = append(priorities, actions...)
	if len(priorities) > 0 {
		out.WriteString("\nWhere to start\n")
		for i, priority := range priorities[:min(3, len(priorities))] {
			fmt.Fprintf(&out, "  %d. %s\n", i+1, priority)
		}
		out.WriteString("  To choose a function to refactor, run ast-metrics plan.\n")
	}
	return out.String()
}

// A stable path tie-break keeps the same recommendation across worker orders.
func topHotspot(files []*pb.File) *pb.File {
	var best *pb.File
	for _, file := range files {
		if !analyzer.IsRefactoringHotspot(file) {
			continue
		}
		if best == nil || file.Stmts.Analyze.Risk.Score > best.Stmts.Analyze.Risk.Score ||
			(file.Stmts.Analyze.Risk.Score == best.Stmts.Analyze.Risk.Score && filePath(file) < filePath(best)) {
			best = file
		}
	}
	return best
}
