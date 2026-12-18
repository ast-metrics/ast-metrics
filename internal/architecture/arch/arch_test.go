package arch

import (
	"reflect"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

// graph builds a file graph from "importing file -> imported files".
// Files ending in .py are units by themselves, the others belong to their
// directory.
func graph(imports map[string][]string) *codegraph.Graph {
	g := &codegraph.Graph{Imports: map[string][]string{}}
	seen := map[string]bool{}
	add := func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		language := "Golang"
		if len(path) > 3 && path[len(path)-3:] == ".py" {
			language = "Python"
		}
		g.Files = append(g.Files, codegraph.File{Path: path, Language: language, Lines: 10})
	}
	for from, targets := range imports {
		add(from)
		for _, to := range targets {
			add(to)
		}
		g.Imports[from] = targets
	}
	return g
}

func build(imports map[string][]string) *Model { return Build(graph(imports), Options{}) }

func levels(v *View, l *Layers) map[string]int {
	out := map[string]int{}
	for i, n := range v.Nodes {
		out[n.Label] = l.Level[i]
	}
	return out
}

func TestLayersFollowDependencies(t *testing.T) {
	m := build(map[string][]string{
		"cmd/main.go":    {"app/run.go", "store/db.go"},
		"app/run.go":     {"store/db.go"},
		"store/db.go":    nil,
		"store/cache.go": nil,
	})
	v := m.Inside("")
	l := v.Layers()
	want := map[string]int{"cmd": 2, "app": 1, "store": 0}
	if got := levels(v, l); !reflect.DeepEqual(got, want) {
		t.Fatalf("levels = %v, want %v", got, want)
	}
	if len(l.Tangles) != 0 || len(l.Back) != 0 {
		t.Fatalf("no cycle expected, got %v %v", l.Tangles, l.Back)
	}
}

func TestTangleIsCutWhereItIsLightest(t *testing.T) {
	m := build(map[string][]string{
		"app/a.go":   {"store/x.go"},
		"app/b.go":   {"store/x.go"},
		"app/c.go":   {"store/x.go"},
		"store/x.go": {"app/a.go"},
	})
	v := m.Inside("")
	l := v.Layers()
	if len(l.Tangles) != 1 {
		t.Fatalf("one tangle expected, got %v", l.Tangles)
	}
	if len(l.Back) != 1 {
		t.Fatalf("one dependency against the layers expected, got %d", len(l.Back))
	}
	for i := range l.Back {
		e := v.Edges[i]
		if v.Nodes[e.From].Label != "store" || v.Nodes[e.To].Label != "app" || e.Imports != 1 {
			t.Fatalf("the single import from store to app should go, got %s -> %s (%d)", v.Nodes[e.From].Label, v.Nodes[e.To].Label, e.Imports)
		}
	}
	if got := levels(v, l); got["app"] != 1 || got["store"] != 0 {
		t.Fatalf("app should sit above store, got %v", got)
	}
}

func TestImportOfAPackageCountsOnce(t *testing.T) {
	// A Go import resolves to every file of the package.
	m := build(map[string][]string{"app/a.go": {"store/x.go", "store/y.go", "store/z.go"}})
	v := m.Inside("")
	if len(v.Edges) != 1 || v.Edges[0].Imports != 1 {
		t.Fatalf("one import expected, got %+v", v.Edges)
	}
}

func TestWrappersAreWalkedThrough(t *testing.T) {
	m := build(map[string][]string{
		"src/main/acme/web/a.go":  {"src/main/acme/core/b.go"},
		"src/main/acme/core/b.go": nil,
	})
	if got := m.Root(); got != "src/main/acme" {
		t.Fatalf("root = %q", got)
	}
	v := m.Map("", 20)
	if got := levels(v, v.Layers()); !reflect.DeepEqual(got, map[string]int{"web": 1, "core": 0}) {
		t.Fatalf("levels = %v", got)
	}
}

func TestTestsAndVendoredCodeAreLeftOut(t *testing.T) {
	m := build(map[string][]string{
		"app/a.go":          nil,
		"app/a_test.go":     {"app/a.go"},
		"vendor/x/x.go":     nil,
		"tests/unit/t.go":   nil,
		".github/tool/t.go": nil,
	})
	if len(m.Files) != 1 || m.Tests != 2 || m.Generated != 2 {
		t.Fatalf("kept %d, tests %d, generated %d", len(m.Files), m.Tests, m.Generated)
	}
}

func kinds(facts []Fact) []string {
	var out []string
	for _, f := range facts {
		out = append(out, f.Kind+" "+Label(f.Dir, f.From)+">"+Label(f.Dir, f.To))
	}
	return out
}

func TestDiffTellsAFirstDependencyFromACycle(t *testing.T) {
	base := build(map[string][]string{
		"cmd/main.go": {"app/a.go"},
		"app/a.go":    {"store/x.go"},
		"store/x.go":  nil,
		"log/l.go":    nil,
	})
	head := build(map[string][]string{
		"cmd/main.go": {"app/a.go"},
		"app/a.go":    {"store/x.go", "log/l.go"},
		"store/x.go":  {"cmd/main.go"},
		"log/l.go":    nil,
	})
	facts := Diff(base, head)
	want := []string{"cycle store>cmd", "dependency app>log"}
	if got := kinds(facts); !reflect.DeepEqual(got, want) {
		t.Fatalf("facts = %v, want %v", got, want)
	}
	if got := facts[0].Path; !reflect.DeepEqual(got, []string{"cmd", "app", "store"}) {
		t.Fatalf("way back = %v", got)
	}
}

func TestDiffSeesNothingInAnEdit(t *testing.T) {
	code := map[string][]string{"app/a.go": {"store/x.go"}, "app/b.go": nil, "store/x.go": nil}
	base := build(code)
	code["app/b.go"] = []string{"store/x.go"} // one more import of a known dependency
	if facts := Diff(base, build(code)); len(facts) != 0 {
		t.Fatalf("no fact expected, got %v", kinds(facts))
	}
}

func TestDiffTellsANewComponentOnce(t *testing.T) {
	base := build(map[string][]string{"app/a.go": {"store/x.go"}, "store/x.go": nil})
	head := build(map[string][]string{
		"app/a.go":        {"store/x.go", "queue/q.go"},
		"store/x.go":      nil,
		"queue/q.go":      {"queue/sub/s.go", "store/x.go"},
		"queue/sub/s.go":  nil,
		"queue/sub/s2.go": nil,
	})
	facts := Diff(base, head)
	if got := kinds(facts); !reflect.DeepEqual(got, []string{"component queue>"}) {
		t.Fatalf("facts = %v", got)
	}
	f := facts[0]
	if !reflect.DeepEqual(f.Uses, []string{"store"}) || !reflect.DeepEqual(f.UsedBy, []string{"app"}) || f.Files != 3 {
		t.Fatalf("uses %v, used by %v, %d files", f.Uses, f.UsedBy, f.Files)
	}
}

func TestDiffTellsWhenACycleOpens(t *testing.T) {
	base := build(map[string][]string{"app/a.go": {"store/x.go"}, "store/x.go": {"app/a.go"}})
	head := build(map[string][]string{"app/a.go": {"store/x.go"}, "store/x.go": nil})
	if got := kinds(Diff(base, head)); !reflect.DeepEqual(got, []string{"untangled store>app"}) {
		t.Fatalf("facts = %v", got)
	}
}

func TestDiffBetweenFilesOfAPackageIsLocal(t *testing.T) {
	base := build(map[string][]string{"pkg/a.py": nil, "pkg/b.py": nil})
	head := build(map[string][]string{"pkg/a.py": {"pkg/b.py"}, "pkg/b.py": nil})
	facts := Diff(base, head)
	if len(facts) != 1 || !facts[0].Local || facts[0].Kind != Dependency {
		t.Fatalf("one local dependency expected, got %+v", facts)
	}
	// The same two files in one Go package are one unit: nothing to tell.
	if facts := Diff(build(map[string][]string{"pkg/a.go": nil, "pkg/b.go": nil}), build(map[string][]string{"pkg/a.go": {"pkg/b.go"}, "pkg/b.go": nil})); len(facts) != 0 {
		t.Fatalf("no fact expected inside a Go package, got %v", kinds(facts))
	}
}

func TestDiffPlacesAFactInTheDeepestDirectory(t *testing.T) {
	base := build(map[string][]string{"lib/http/a.go": nil, "lib/json/b.go": nil, "app/c.go": {"lib/http/a.go"}})
	head := build(map[string][]string{"lib/http/a.go": {"lib/json/b.go"}, "lib/json/b.go": nil, "app/c.go": {"lib/http/a.go"}})
	facts := Diff(base, head)
	if len(facts) != 1 || facts[0].Dir != "lib" || facts[0].Depth != 1 {
		t.Fatalf("one fact in lib expected, got %+v", facts)
	}
}

func TestDiffTellsWhoElseNowDependsOnTheTarget(t *testing.T) {
	base := build(map[string][]string{
		"cmd/main.go": {"app/a.go"},
		"app/a.go":    {"store/x.go"},
		"store/x.go":  nil,
		"mail/m.go":   nil,
	})
	head := build(map[string][]string{
		"cmd/main.go": {"app/a.go"},
		"app/a.go":    {"store/x.go"},
		"store/x.go":  {"mail/m.go"},
		"mail/m.go":   nil,
	})
	facts := Diff(base, head)
	if len(facts) != 1 || !reflect.DeepEqual(facts[0].Spread, []string{"app", "cmd"}) {
		t.Fatalf("app and cmd now depend on mail through store, got %+v", facts)
	}
}

func TestPortraitsReadRolesFromPositionAndLibraries(t *testing.T) {
	g := graph(map[string][]string{
		"cmd/main.go":  {"api/h.go", "jobs/j.go"},
		"api/h.go":     {"core/c.go"},
		"jobs/j.go":    {"core/c.go"},
		"core/c.go":    {"store/s.go"},
		"store/s.go":   {"kit/k.go"},
		"kit/k.go":     nil,
		"tools/gen.go": nil,
	})
	g.Libraries = map[string][]string{"api/h.go": {"net/http", "fmt"}, "store/s.go": {"database/sql"}}
	m := Build(g, Options{})
	v := m.Inside("")
	got := map[string]string{}
	for i, p := range v.Portraits(v.Layers()) {
		got[v.Nodes[i].Label] = p.Role
		if len(p.Speaks) > 0 {
			got[v.Nodes[i].Label] += ", " + p.Speaks[0].What
		}
	}
	want := map[string]string{"cmd": Entry, "api": Feature + ", serves HTTP", "jobs": Feature, "core": Core, "store": Core + ", stores data", "kit": Foundation, "tools": Alone}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

// A long file that imports nothing and that nothing imports is a table,
// not code: it would weigh on the map without being part of the design.
func TestBuildLeavesDataOut(t *testing.T) {
	g := graph(map[string][]string{
		"app/a.py":           {"app/b.py"},
		"app/b.py":           nil,
		"app/emoji_table.py": nil,
		"app/lang/fr.py":     nil,
	})
	for i := range g.Files {
		if g.Files[i].Path == "app/emoji_table.py" {
			g.Files[i].Lines = 4000
		}
	}
	m := Build(g, Options{})
	if len(m.Files) != 2 || m.Data != 2 {
		t.Fatalf("2 files of code and 2 of data expected, got %d and %d", len(m.Files), m.Data)
	}
}

// Two cycles: one costs 1 import to open and frees two components, the
// other costs 5 and frees two. The cheap one comes first.
func TestPlanStartsWithTheBestBargain(t *testing.T) {
	m := build(map[string][]string{
		"a/a.py":  {"b/b.py"},
		"b/b.py":  {"a/a.py"},
		"c/c1.py": {"d/d.py"}, "c/c2.py": {"d/d.py"}, "c/c3.py": {"d/d.py"}, "c/c4.py": {"d/d.py"}, "c/c5.py": {"d/d.py"},
		"d/d.py": {"c/c1.py", "c/c2.py", "c/c3.py", "c/c4.py", "c/c5.py", "c/c1.py"},
	})
	v := m.Inside("")
	steps := v.Plan(v.Layers())
	if len(steps) != 2 || steps[0].Imports != 1 || steps[0].Freed != 2 || steps[0].Left != 2 || steps[1].Left != 0 {
		t.Fatalf("got %+v", steps)
	}
}

func TestDiffCycleTracksEveryChangedLink(t *testing.T) {
	before := build(map[string][]string{"a/a.go": nil, "b/b.go": nil, "c/c.go": {"a/a.go"}})
	after := build(map[string][]string{"a/a.go": {"b/b.go"}, "b/b.go": {"c/c.go"}, "c/c.go": {"a/a.go"}})
	for _, test := range []struct {
		from, to *Model
		changed  ReturnStep
	}{
		{before, after, ReturnStep{"b", "c", false, true}},
		{after, before, ReturnStep{"b", "c", true, false}},
	} {
		got := Diff(test.from, test.to)[0].ReturnSteps
		want := []ReturnStep{test.changed, {"c", "a", true, true}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("return path = %v, want %v", got, want)
		}
	}
}
