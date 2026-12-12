package arch

import (
	"fmt"
	"math"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

// studied builds the model of a small project: web uses shop, shop uses
// core, and billing stands apart.
func studied(changes []Change) *Model {
	files := []codegraph.File{
		{Path: "web/page.py", Language: "Python", Lines: 10},
		{Path: "shop/cart.py", Language: "Python", Lines: 10},
		{Path: "shop/hidden.py", Language: "Python", Lines: 10},
		{Path: "core/money.py", Language: "Python", Lines: 10},
		{Path: "billing/invoice.py", Language: "Python", Lines: 10},
	}
	m := Build(&codegraph.Graph{Files: files, Imports: map[string][]string{
		"web/page.py":  {"shop/cart.py"},
		"shop/cart.py": {"core/money.py", "shop/hidden.py"},
	}}, Options{})
	m.Study(changes)
	return m
}

func portraitsOf(m *Model) (*View, map[string]Portrait) {
	v := m.Inside("")
	found := map[string]Portrait{}
	for i, p := range v.Portraits(v.Layers()) {
		found[v.Nodes[i].ID] = p
	}
	return v, found
}

func TestAChangeReachesWhatDependsOnItDirectlyOrNot(t *testing.T) {
	_, p := portraitsOf(studied(nil))
	// core is used by shop/cart, itself used by web: 20 of the 40 lines
	// that are not core's. shop/hidden uses nothing and billing stands apart.
	if got := p["core"].Touches; got != 50 {
		t.Errorf("core touches %d%%, want 50", got)
	}
	if got := p["shop"].Touches; got != 33 {
		t.Errorf("shop touches %d%%, want 33 (web, 10 of 30 lines)", got)
	}
	if got := p["web"].Touches + p["billing"].Touches; got != 0 {
		t.Errorf("nothing depends on web or billing, got %d", got)
	}
}

func TestTheSurfaceIsWhatTheOthersImport(t *testing.T) {
	_, p := portraitsOf(studied(nil))
	if got := p["shop"].Surface; got != 1 {
		t.Errorf("shop shows %d files, want 1: hidden.py is used by shop alone", got)
	}
}

func TestPropagationIsTheShareOfFilesAChangeReaches(t *testing.T) {
	// Reached, itself included: page 4 (itself, cart, money, hidden),
	// cart 3, hidden 1, money 1, invoice 1: 10 of 25.
	if got := studied(nil).Propagation(); math.Abs(got-40) > 1e-9 {
		t.Errorf("propagation = %v, want 40", got)
	}
}

func TestWhatChangesTogetherWithoutAnImportIsTold(t *testing.T) {
	var changes []Change
	for i := 0; i < 6; i++ {
		changes = append(changes, Change{Author: "ada", Files: []string{"billing/invoice.py", "core/money.py"}})
	}
	changes = append(changes, Change{Author: "bob", Files: []string{"web/page.py"}})
	v, p := portraitsOf(studied(changes))
	billing := p["billing"]
	if billing.Commits != 6 || billing.Authors != 1 || billing.Lead != "ada" || billing.LeadShare != 100 {
		t.Errorf("billing: %+v", billing)
	}
	if len(billing.Together) != 1 || v.Nodes[billing.Together[0].With].ID != "core" || billing.Together[0].Linked || billing.Together[0].Commits != 6 {
		t.Errorf("billing changes with %+v, want core, without an import", billing.Together)
	}
	if len(p["web"].Together) != 0 {
		t.Errorf("web changed alone, got %+v", p["web"].Together)
	}
}

func TestAHotspotIsAFileThatChangesOftenAndIsHardToRead(t *testing.T) {
	var changes []Change
	for i := 0; i < 8; i++ {
		changes = append(changes, Change{Author: "ada", Files: []string{"shop/cart.py", "core/money.py"}})
	}
	m := studied(changes)
	// cart changes as often as money, and is the harder of the two; hidden
	// is harder still but nobody touches it.
	m.Weigh(map[string]int{"shop/cart.py": 40, "core/money.py": 20, "shop/hidden.py": 90})
	v := m.Inside("")
	hot := v.Hotspots(5)
	if len(hot) != 2 || hot[0].Path != "shop/cart.py" || hot[1].Path != "core/money.py" || hot[0].Commits != 8 || hot[0].Complexity != 40 {
		t.Errorf("hotspots = %+v", hot)
	}
	if v.Nodes[hot[0].Node].ID != "shop" {
		t.Errorf("cart belongs to %s", v.Nodes[hot[0].Node].ID)
	}
}

func TestWhatBuildsOrShowsAProjectIsNotPartOfIt(t *testing.T) {
	for path, want := range map[string]bool{
		"_examples/rest/main.go":   true,
		"middleware/_fixture/a.go": true,
		"middleware/logger.go":     false,
		"pkg/_private/mod.py":      false,
	} {
		if got := IsTest(path); got != want {
			t.Errorf("IsTest(%q) = %v, want %v", path, got, want)
		}
	}
	for path, want := range map[string]bool{
		"noxfile.py":            true,
		"web/vite.config.ts":    true,
		"gulpfile.js":           true,
		"crates/core/build.rs":  true,
		"src/config.ts":         false,
		"app/setup_database.py": false,
	} {
		if got := IsGenerated(path); got != want {
			t.Errorf("IsGenerated(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestTheCoreIsTheLargestGroupOfFilesThatAllDependOnEachOther(t *testing.T) {
	// a, b and c import each other in a ring; top uses the ring, the ring
	// uses base, and loose stands apart: 3 files of 6 make the core.
	var files []codegraph.File
	for _, name := range []string{"ring/a.py", "ring/b.py", "ring/c.py", "app/top.py", "lib/base.py", "misc/loose.py"} {
		files = append(files, codegraph.File{Path: name, Language: "Python", Lines: 10})
	}
	m := Build(&codegraph.Graph{Files: files, Imports: map[string][]string{
		"ring/a.py":  {"ring/b.py"},
		"ring/b.py":  {"ring/c.py"},
		"ring/c.py":  {"ring/a.py", "lib/base.py"},
		"app/top.py": {"ring/a.py"},
	}}, Options{})
	m.Study(nil)
	v := m.Inside("")
	s := v.Shape()
	if s.Kind != CorePeriphery || s.Core != 3 || s.Share != 50 {
		t.Fatalf("shape = %+v", s)
	}
	// base is reached by as much as the core and reaches less: shared. top
	// reaches as much and is reached by less: control. loose is periphery.
	if s.Shared != 1 || s.Control != 1 || s.Periphery != 1 {
		t.Errorf("shared %d, control %d, periphery %d", s.Shared, s.Control, s.Periphery)
	}
	if len(s.Holds) != 1 || v.Nodes[s.Holds[0].Node].ID != "ring" || s.Holds[0].Files != 3 {
		t.Errorf("the core is held by %+v", s.Holds)
	}
	if studied(nil).Inside("").Shape().Kind != Hierarchical {
		t.Errorf("a project without a cycle is hierarchical")
	}
}

func TestCodeThatExistsTwiceIsACopy(t *testing.T) {
	block := ""
	for i := 0; i < 8; i++ {
		block += fmt.Sprintf("    total_amount_%d = compute_the_amount(order_%d, customer)\n", i, i)
	}
	sources := map[string]string{
		"shop/cart.py":       "def cart():\n" + block + "    return finish(total_amount_0)\n",
		"billing/invoice.py": "# the same, pasted\ndef invoice():\n\n" + block + "    return send(total_amount_1)\n",
		"core/money.py":      "def zero():\n    return nothing_at_all()\n",
	}
	var files []codegraph.File
	for _, path := range []string{"billing/invoice.py", "core/money.py", "shop/cart.py"} {
		files = append(files, codegraph.File{Path: path, Language: "Python", Lines: 12})
	}
	m := Build(&codegraph.Graph{Files: files, Imports: map[string][]string{"shop/cart.py": {"core/money.py"}, "billing/invoice.py": {"core/money.py"}}}, Options{})
	m.ReadCopies(func(path string) []byte { return []byte(sources[path]) })
	v, p := portraitsOf(m)
	// 8 lines of 10 in each of the two files, none in the third.
	if p["shop"].CopiedLines != 8 || p["shop"].Copied != 80 || p["core"].Copied != 0 {
		t.Errorf("shop %+v, core %+v", p["shop"], p["core"])
	}
	if len(p["shop"].Twins) != 1 || v.Nodes[p["shop"].Twins[0].With].ID != "billing" || p["shop"].Twins[0].Lines != 8 {
		t.Errorf("shop shares with %+v", p["shop"].Twins)
	}
	if got := m.Copied(); got < 72 || got > 73 {
		t.Errorf("copied = %v, want 16 lines of 22", got)
	}
}

func TestLinesJustWrittenThatExistElsewhereArePasted(t *testing.T) {
	block := ""
	for i := 0; i < 9; i++ {
		block += fmt.Sprintf("    total_amount_%d = compute_the_amount(order_%d, customer)\n", i, i)
	}
	sources := map[string]string{
		"shop/cart.py":       "def cart():\n" + block + "    return finish(total_amount_0)\n",
		"billing/invoice.py": "# pasted\ndef invoice():\n\n" + block + "    return send(total_amount_1)\n",
	}
	var files []codegraph.File
	for _, path := range []string{"billing/invoice.py", "shop/cart.py"} {
		files = append(files, codegraph.File{Path: path, Language: "Python", Lines: 12})
	}
	m := Build(&codegraph.Graph{Files: files, Imports: map[string][]string{}}, Options{})
	m.ReadCopies(func(path string) []byte { return []byte(sources[path]) })
	got := m.Pasted(func(path string, line int) bool { return path == "billing/invoice.py" })
	if len(got) != 1 || got[0] != (Paste{File: "billing/invoice.py", Line: 4, Lines: 9, In: "shop/cart.py", At: 2}) {
		t.Errorf("pasted = %+v", got)
	}
	if got := m.Pasted(func(string, int) bool { return false }); len(got) != 0 {
		t.Errorf("nothing was written, yet %+v", got)
	}
}

func TestTheSameImportsAreNotACopy(t *testing.T) {
	block := "import (\n"
	for _, name := range []string{"analyzer", "configuration", "engine", "report", "storage", "watcher", "command"} {
		block += "\t\"github.com/example/project/internal/" + name + "\"\n"
	}
	block += "\tpb \"github.com/example/project/proto\"\n)\n"
	sources := map[string]string{"a/a.go": "package a\n\n" + block + "func A() {}\n", "b/b.go": "package b\n\n" + block + "func B() {}\n"}
	files := []codegraph.File{{Path: "a/a.go", Language: "Go", Lines: 12}, {Path: "b/b.go", Language: "Go", Lines: 12}}
	m := Build(&codegraph.Graph{Files: files, Imports: map[string][]string{}}, Options{})
	m.ReadCopies(func(path string) []byte { return []byte(sources[path]) })
	if got := m.Copied(); got != 0 {
		t.Errorf("copied = %v, want 0: %v", got, m.CopiedLines())
	}
}

func TestAComponentStandsOnWhatItDependsOnDirectlyOrNot(t *testing.T) {
	_, p := portraitsOf(studied(nil))
	// web uses shop/cart, which uses shop/hidden and core: 30 of the 40
	// lines that are not web's. shop stands on core alone, and core on
	// nothing.
	if got := p["web"]; got.StandsOn != 75 || got.StandsOnLines != 30 {
		t.Errorf("web stands on %d%% (%d lines), want 75%% (30)", got.StandsOn, got.StandsOnLines)
	}
	if got := p["shop"].StandsOn; got != 33 {
		t.Errorf("shop stands on %d%%, want 33 (core, 10 of 30 lines)", got)
	}
	if got := p["core"].StandsOn + p["billing"].StandsOn; got != 0 {
		t.Errorf("core and billing depend on nothing, got %d", got)
	}
}

// A directory that only holds packages with nothing in common is caught
// in a cycle no package is part of: the map opens it.
func TestTheMapOpensADrawer(t *testing.T) {
	g := &codegraph.Graph{Imports: map[string][]string{
		"internal/config/config.go": {"api/client.go"},
		"api/client.go":             {"internal/text/text.go"},
		"api/server.go":             {"api/client.go"},
		"cmd/main.go":               {"api/server.go", "internal/config/config.go"},
	}}
	for _, p := range []string{"internal/config/config.go", "internal/text/text.go", "api/client.go", "api/server.go", "cmd/main.go"} {
		g.Files = append(g.Files, codegraph.File{Path: p, Language: "Golang", Lines: 100})
	}
	m := Build(g, Options{})
	closed := []string{"api", "cmd", "internal"}
	if tangles := m.Cover("", closed).Layers().Tangles; len(tangles) != 1 {
		t.Fatalf("closed, internal and api are caught together: %v", tangles)
	}
	v := m.Cover("", m.undrawer("", closed, 100))
	if tangles := v.Layers().Tangles; len(tangles) != 0 {
		t.Errorf("a cycle is told that no package is part of: %v", tangles)
	}
	found := map[string]bool{}
	for _, n := range v.Nodes {
		found[n.ID] = true
	}
	if !found["internal/config"] || !found["internal/text"] || found["internal"] || !found["api"] {
		t.Errorf("internal alone should be opened: %v", found)
	}
}

// A directory whose parts stay caught in the cycle is left closed.
func TestTheMapKeepsACycleThatIsReal(t *testing.T) {
	g := &codegraph.Graph{Imports: map[string][]string{
		"domain/model/order.go": {"infra/db/store.go"},
		"infra/db/store.go":     {"domain/model/order.go"},
		"domain/rules/price.go": {"domain/model/order.go"},
	}}
	for _, p := range []string{"domain/model/order.go", "domain/rules/price.go", "infra/db/store.go", "infra/http/server.go"} {
		g.Files = append(g.Files, codegraph.File{Path: p, Language: "PHP", Lines: 100})
	}
	m := Build(g, Options{})
	kept := m.undrawer("", []string{"domain", "infra"}, 100)
	if len(kept) != 2 {
		t.Errorf("the cycle between domain and infra is real, and they stay closed: %v", kept)
	}
}
