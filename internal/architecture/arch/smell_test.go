package arch

import (
	"fmt"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

func smellsOf(m *Model) (*View, map[string][]Smell) {
	v := m.Inside("")
	found := map[string][]Smell{}
	for _, s := range v.Smells(v.Layers()) {
		found[s.Kind] = append(found[s.Kind], s)
	}
	return v, found
}

func project(imports map[string][]string, sizes map[string]int) *Model {
	seen := map[string]bool{}
	var files []codegraph.File
	add := func(path string) {
		if !seen[path] {
			seen[path] = true
			lines := sizes[path]
			if lines == 0 {
				lines = 10
			}
			files = append(files, codegraph.File{Path: path, Language: "Python", Lines: lines})
		}
	}
	for from, targets := range imports {
		add(from)
		for _, to := range targets {
			add(to)
		}
	}
	for path := range sizes {
		add(path)
	}
	return Build(&codegraph.Graph{Files: files, Imports: imports}, Options{})
}

func TestAHubIsUsedByManyAndUsesMany(t *testing.T) {
	imports := map[string][]string{"hub/h.py": {}}
	for i := 0; i < 4; i++ {
		imports[fmt.Sprintf("user%d/u.py", i)] = []string{"hub/h.py"}
		imports["hub/h.py"] = append(imports["hub/h.py"], fmt.Sprintf("dep%d/d.py", i))
	}
	v, found := smellsOf(project(imports, nil))
	if len(found[Hub]) != 1 || v.Nodes[found[Hub][0].Node].ID != "hub" {
		t.Errorf("hubs = %+v", found[Hub])
	}
}

func TestAStableComponentShouldNotDependOnAnUnstableOne(t *testing.T) {
	// core is relied on by three and depends on one, volatile, that itself
	// depends on three others: volatile is the easier of the two to change.
	v, found := smellsOf(project(map[string][]string{
		"a/a.py":        {"core/c.py"},
		"b/b.py":        {"core/c.py"},
		"c/c.py":        {"core/c.py"},
		"core/c.py":     {"volatile/v.py"},
		"volatile/v.py": {"x/x.py", "y/y.py", "z/z.py"},
	}, nil))
	if len(found[UnstableDep]) != 1 || v.Nodes[found[UnstableDep][0].Node].ID != "core" || v.Nodes[found[UnstableDep][0].Others[0]].ID != "volatile" {
		t.Errorf("unstable dependencies = %+v", found[UnstableDep])
	}
}

func TestAGodComponentIsAnOutlierOfTheSizes(t *testing.T) {
	sizes := map[string]int{"god/g.py": 5000}
	for i := 0; i < 9; i++ {
		sizes[fmt.Sprintf("m%d/m.py", i)] = 100 + 10*i
	}
	// A large file that imports nothing would be taken for a table of data.
	v, found := smellsOf(project(map[string][]string{"god/g.py": {"m0/m.py"}}, sizes))
	if len(found[God]) != 1 || v.Nodes[found[God][0].Node].ID != "god" {
		t.Errorf("god components = %+v", found[God])
	}
}

func TestAnInterfaceThatKeepsChangingWithItsUsersIsUnstable(t *testing.T) {
	imports := map[string][]string{}
	var changes []Change
	for i := 0; i < 12; i++ {
		user := fmt.Sprintf("app/u%d.py", i)
		imports[user] = []string{"api/contract.py", "api/steady.py"}
		for k := 0; k < 3; k++ {
			changes = append(changes, Change{Author: "ada", Files: []string{"api/contract.py", user}})
		}
	}
	m := project(imports, nil)
	m.Study(changes)
	_, found := smellsOf(m)
	if len(found[UnstableInterface]) != 1 || found[UnstableInterface][0].Path != "api/contract.py" {
		t.Errorf("unstable interfaces = %+v", found[UnstableInterface])
	}
}
