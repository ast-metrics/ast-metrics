package render

import (
	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"testing"
)

func TestExplorerFiles(t *testing.T) {
	m := arch.Build(&codegraph.Graph{Files: []codegraph.File{
		{Path: "a/main.go", Lines: 10}, {Path: "a/sub/lib.go", Lines: 11}, {Path: "b/main.go", Lines: 12},
	}}, arch.Options{})
	p := NewStory("repo", "")
	p.Moment("before", m.Map("", 10), nil, 0)
	p.Today("now", m.Map("", 10), m, nil, 0)
	if len(p.files) != 3 {
		t.Fatal(p.files)
	}
	for _, n := range p.views["@0"].Nodes {
		if len(n.Members) != 0 {
			t.Fatal("old revision contains current files")
		}
	}
	for _, id := range []string{"@1", "", "a"} {
		v := p.views[id]
		if len(v.Nodes) < 2 {
			t.Fatal("missing view", id)
		}
		for _, n := range v.Nodes {
			if len(n.Members) != n.Files {
				t.Fatalf("%s: wrong file count for %s", id, n.ID)
			}
			for _, i := range n.Members {
				if id == "a" && p.files[i].Path == "b/main.go" {
					t.Fatal("file outside component")
				}
				if id == "a" && n.ID == "a/sub" && p.files[i].Path != "a/sub/lib.go" {
					t.Fatal("wrong owner")
				}
			}
		}
	}
}
