package architecture

import (
	"fmt"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
)

type changePanel struct {
	changeItem
	Title    string
	Diagrams []diagram
}

type diagram struct {
	Stage, Caption string
	Height         int
	Nodes          []diagramNode
	Links          []diagramLink
	Files          []string
	Empty, Badge   string
	BadgeY         int
}

type diagramNode struct {
	X, Y        int
	Name, Short string
}

type diagramLink struct {
	Path, State string
}

func (d *diagram) node(x, y int, name string) {
	short := name
	if r := []rune(name); len(r) > 13 {
		short = "…" + string(r[len(r)-12:])
	}
	d.Nodes = append(d.Nodes, diagramNode{x, y, name, short})
}

func panelFor(f arch.Fact) changePanel {
	p := changePanel{changeItem: describeChange(f)}
	switch f.Kind {
	case arch.Cycle, arch.Dependency:
		p.Title = f.From + " now imports " + f.To
	case arch.Dropped, arch.Untangled:
		p.Title = f.From + " no longer imports " + f.To
	case arch.Component:
		p.Title = f.From + " was added"
	case arch.Disappeared:
		p.Title = f.From + " was removed"
	}
	for _, stage := range []string{"Before", "After"} {
		d := diagram{Stage: stage, Height: 278}
		if f.To == "" {
			d.component(f)
		} else {
			d.dependency(f)
		}
		p.Diagrams = append(p.Diagrams, d)
	}
	return p
}

func (d *diagram) component(f arch.Fact) {
	if (d.Stage == "Before") == (f.Kind == arch.Component) {
		d.Empty = "Component absent"
		return
	}
	d.Caption = count(f.Files, "file", "files") + " · " + count(f.Lines, "line", "lines")
	if len(f.Uses) == 0 && len(f.UsedBy) == 0 {
		d.node(225, 51, f.From)
		d.Files = f.FileExamples
		return
	}
	// A focused slice through the new component, with full lists below.
	y := 139
	if len(f.UsedBy) == 0 {
		y -= 49
	}
	if len(f.Uses) == 0 {
		y += 49
	}
	d.node(225, y, f.From)
	if len(f.UsedBy) > 0 {
		d.node(225, y-98, f.UsedBy[0])
		d.Links = append(d.Links, diagramLink{fmt.Sprintf("M225 %d v39", y-73), "added"})
	}
	if len(f.Uses) > 0 {
		d.node(225, y+98, f.Uses[0])
		d.Links = append(d.Links, diagramLink{fmt.Sprintf("M225 %d v39", y+25), "added"})
	}
}

// Keep positions stable across revisions. Only draw edges that exist in
// that revision, even if several imports on the return path changed.
func (d *diagram) dependency(f arch.Fact) {
	adding := f.Kind == arch.Cycle || f.Kind == arch.Dependency
	active := (d.Stage == "After") == adding
	y := 103
	if len(f.ReturnSteps) == 0 {
		y = 149
	}
	if active || !f.NewCaller {
		d.node(108, y, f.From)
	}
	if active || !f.NewTarget {
		d.node(342, y, f.To)
	}
	d.Caption = "No direct import"
	if active {
		state := "added"
		if !adding {
			state = "removed"
		}
		if f.Kind == arch.Cycle {
			state = "risk"
		}
		d.Links = append(d.Links, diagramLink{fmt.Sprintf("M108 %d v-14 Q108 %d 141 %d H309 Q342 %d 342 %d V%d", y-25, y-78, y-78, y-78, y-45, y-34), state})
		d.Caption = count(f.Imports, "import", "imports")
		d.BadgeY = y - 78
		d.Badge = "+ Added"
		if !adding {
			d.Badge = "− Removed"
		}
	}
	if f.Kind == arch.Cycle || f.Kind == arch.Untangled {
		if active {
			d.Caption = "Cycle present"
			if adding {
				d.Caption = "Cycle introduced"
			}
		} else {
			d.Caption = "No cycle here"
			if !adding {
				d.Caption = "Cycle broken"
			}
		}
	}

	d.returnPath(f.ReturnSteps)
	if len(d.Nodes) == 0 {
		d.Empty = "Both components absent"
	}
}

func (d *diagram) returnPath(steps []arch.ReturnStep) {
	present := func(s arch.ReturnStep) bool {
		if d.Stage == "Before" {
			return s.Before
		}
		return s.After
	}
	n := len(steps)
	for i, step := range steps {
		targetY := 103 + 115*(i+1)
		if i < n-1 && (present(step) || present(steps[i+1])) {
			d.node(225, targetY, step.To)
		}
		d.Height = max(d.Height, targetY-55)
		if !present(step) {
			continue
		}
		path := fmt.Sprintf("M225 %d v56", targetY-90)
		switch {
		case n == 1:
			path = "M342 128 V178 Q342 212 308 212 H142 Q108 212 108 178 V137"
		case i == 0:
			path = "M342 128 V180 Q342 218 314 218"
		case i == n-1:
			path = fmt.Sprintf("M144 %d H139 Q108 %d 108 %d V137", targetY-115, targetY-115, targetY-146)
		}
		state := "steady"
		if !step.Before {
			state = "risk"
		} else if !step.After {
			state = "removed"
		}
		d.Links = append(d.Links, diagramLink{path, state})
	}
}

func fileLabel(s string) string {
	name := s[strings.LastIndex(s, "/")+1:]
	if r := []rune(name); len(r) > 34 {
		return string(r[:16]) + "…" + string(r[len(r)-16:])
	}
	return name
}
