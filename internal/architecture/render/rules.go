package render

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
)

// Rules writes the architecture of a view as instructions: something to
// paste in the notes a team, or the coding agent it works with, reads
// before touching the code.
func Rules(v *arch.View, l *arch.Layers) string {
	var b strings.Builder
	b.WriteString("## Architecture\n\n")
	b.WriteString("These rules describe the code as it is: they were read from its imports by `ast-metrics`, not written by hand.\n\n")
	b.WriteString("Components are directories, in bands listed from top to bottom. **A component may import a component of its own band or of a band below, never of a band above, and never one that already depends on it**, even indirectly.\n\n")
	portraits := v.Portraits(l)
	var apart []string
	for _, band := range []struct{ role, name, meaning string }{
		{arch.Entry, "Entry points", "nothing imports them"},
		{arch.Feature, "Features", "they use more than they are used"},
		{arch.Shared, "Shared", "they are used more than they use"},
		{arch.Core, "Core", "half of the rest or more is built on them"},
		{arch.Foundation, "Foundations", "they import no other component"},
	} {
		var members []string
		for i, p := range portraits {
			if p.Role == band.role {
				members = append(members, "`"+ruled(v.Nodes[i].Label)+"`")
			}
		}
		if len(members) > 0 {
			sort.Strings(members)
			fmt.Fprintf(&b, "- **%s** (%s): %s\n", band.name, band.meaning, strings.Join(members, ", "))
		}
	}
	for i, p := range portraits {
		if p.Role == arch.Alone {
			apart = append(apart, "`"+ruled(v.Nodes[i].Label)+"`")
		}
	}
	if len(apart) > 0 {
		sort.Strings(apart)
		fmt.Fprintf(&b, "\n%s connected to none of the others, and should stay so unless that is the point of your change.\n", strings.Join(apart, ", ")+map[bool]string{true: " is", false: " are"}[len(apart) == 1])
	}
	back := Against(v, l)
	if len(back) == 0 {
		b.WriteString("\nThere is no exception today. Keep it so.\n")
	} else {
		fmt.Fprintf(&b, "\n%s today. They are debt: never add to them, and remove one when your change touches it.\n\n", plural(len(back), "import path breaks this rule", "import paths break this rule"))
		for _, e := range back {
			fmt.Fprintf(&b, "- `%s` imports `%s` (%s)\n", ruled(v.Nodes[e.From].Label), ruled(v.Nodes[e.To].Label), plural(e.Imports, "import", "imports"))
		}
	}
	care(&b, v, portraits)
	fmt.Fprintf(&b, "\nBefore you call a change done, run `ast-metrics architecture --since HEAD`. It says in a second what your uncommitted work did to the architecture: %d %s against the layers today. If it reports a new cycle, move the code instead of keeping the import. If it reports lines that already exist elsewhere, call what is there instead of keeping the copy. With `--strict` it fails when the change made things worse, which makes it a hook.\n", len(back), map[bool]string{true: "dependency runs", false: "dependencies run"}[len(back) == 1])
	return b.String()
}

// ruled names a component in the rules: the files at the root of the
// project, which the map calls *, read better as a path.
func ruled(label string) string {
	if label == "*" {
		return "./*"
	}
	return label
}

// wide is the share of the rest of the code from which a component is
// worth a warning: a change to it reaches a quarter of the project.
const wide = 25

// care adds what the imports alone do not say of a change: how far it
// reaches, and what else has to change with it.
func care(b *strings.Builder, v *arch.View, portraits []arch.Portrait) {
	var far, together []string
	for i, p := range portraits {
		if p.Touches >= wide {
			line := fmt.Sprintf("- `%s`: %d%% of the rest of the code depends on it, directly or not", ruled(v.Nodes[i].Label), p.Touches)
			if p.Surface > 0 && v.Nodes[i].Files > 1 {
				line += fmt.Sprintf(". The others import %d of its %d files: keep what those show as it is, or change their callers in the same commit", p.Surface, v.Nodes[i].Files)
			}
			far = append(far, line+".")
		}
		for _, t := range p.Together {
			if !t.Linked && i < t.With {
				together = append(together, fmt.Sprintf("- `%s` and `%s` (%d commits over the last year)", ruled(v.Nodes[i].Label), ruled(v.Nodes[t.With].Label), t.Commits))
			}
		}
	}
	if len(far) > 0 {
		sort.Strings(far)
		b.WriteString("\nA change to these reaches far. Run the whole test suite after touching them:\n\n" + strings.Join(far, "\n") + "\n")
	}
	type shared struct {
		a, b  string
		lines int
	}
	// Each component names its largest twins only: a pair is read from
	// whichever side kept it.
	var copies []shared
	paired := map[[2]int]bool{}
	for i, p := range portraits {
		for _, t := range p.Twins {
			a, b := i, t.With
			if a > b {
				a, b = b, a
			}
			if t.Lines >= 30 && !paired[[2]int{a, b}] {
				paired[[2]int{a, b}] = true
				copies = append(copies, shared{ruled(v.Nodes[a].Label), ruled(v.Nodes[b].Label), t.Lines})
			}
		}
	}
	if len(copies) > 0 {
		sort.Slice(copies, func(x, y int) bool {
			if copies[x].lines != copies[y].lines {
				return copies[x].lines > copies[y].lines
			}
			return copies[x].a+copies[x].b < copies[y].a+copies[y].b
		})
		if len(copies) > 5 {
			copies = copies[:5]
		}
		b.WriteString("\nThese hold copies of the same code. Before you write something there, look for it in the other, and never paste a third copy: move what is shared to one place both can import.\n\n")
		for _, c := range copies {
			fmt.Fprintf(b, "- `%s` and `%s` (%d lines)\n", c.a, c.b, c.lines)
		}
	}
	if len(together) > 0 {
		sort.Strings(together)
		b.WriteString("\nThese change together though neither imports the other. When your change touches one, check whether the other has to follow:\n\n" + strings.Join(together, "\n") + "\n")
	}
}
