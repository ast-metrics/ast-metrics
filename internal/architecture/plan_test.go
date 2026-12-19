package architecture

import (
	"strings"
	"testing"
)

func TestPlanPriorities(t *testing.T) {
	x := Intervention{Cognitive: 40, Cyclomatic: 15, Commits: 5, TopShare: 80, Importers: 3, Tests: 1}
	if !x.rank() || x.Points != 48 || x.Effort != "medium" {
		t.Fatal(x)
	}
	for points, want := range map[int]string{5: "No single branch", 20: "Can a guard clause"} {
		x := Intervention{Cognitive: 40, Tests: 1, DecisionLine: 7, DecisionPoints: points}
		if !x.rank() || !strings.Contains(x.Action, want) {
			t.Fatalf("%d points of 40: %q", points, x.Action)
		}
	}
	if (&Intervention{Commits: 60}).rank() {
		t.Fatal("activity alone should not trigger a recommendation")
	}
}
func TestPlanNoGit(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"a.ts", "b.ts", "c.ts"} {
		write(t, root, file, "export function cost(x:number){if(x){if(x>2){if(x>5){return 1}}}return 0}")
	}
	write(t, root, "a.test.ts", "import {cost} from './a'; cost(1)")
	p, err := RefactoringPlan(root, 2)
	if err != nil {
		t.Fatal(err)
	}
	if p.History || p.Candidates != 3 || len(p.Items) != 2 || p.Items[0].File != "b.ts" || p.Items[1].File != "c.ts" || p.Items[0].DecisionLine != 1 {
		t.Fatalf("%+v", p)
	}
}
func TestPlanGroupsCycles(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/a.ts", "import {b} from '../b/b'; export function a(){return b()}")
	write(t, root, "b/b.ts", "import {a} from '../a/a'; export function b(){return a()}")
	p, err := RefactoringPlan(root, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0].CycleTarget != "b/b.ts" {
		t.Fatalf("%+v", p)
	}
}
