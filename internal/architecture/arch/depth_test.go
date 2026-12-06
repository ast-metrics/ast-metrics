package arch

import (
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
