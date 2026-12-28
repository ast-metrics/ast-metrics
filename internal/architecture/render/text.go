package render

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
)

// Against lists the dependencies of a view that run against its layers,
// heaviest first.
func Against(v *arch.View, l *arch.Layers) []arch.Edge {
	var back []arch.Edge
	for i, e := range v.Edges {
		if l.Back[i] {
			back = append(back, e)
		}
	}
	sort.SliceStable(back, func(i, j int) bool { return back[i].Imports > back[j].Imports })
	return back
}

// Summary says a view in one sentence.
func Summary(v *arch.View, l *arch.Layers) string {
	files, lines := 0, 0
	for _, n := range v.Nodes {
		files += n.Files
		lines += n.Lines
	}
	s := fmt.Sprintf("%s, %s, in %s on %s.", plural(files, "file", "files"), Size(lines), plural(len(v.Nodes), "component", "components"), plural(l.Height, "layer", "layers"))
	back := Against(v, l)
	if len(back) == 0 {
		return s + " Every dependency points down."
	}
	imports := 0
	for _, e := range back {
		imports += e.Imports
	}
	tangled := 0
	for _, t := range l.Tangles {
		tangled += len(t)
	}
	return s + fmt.Sprintf(" %s caught in cycles: %s, %s in all, would have to go for the layers to hold.",
		plural(tangled, "component is", "components are"), plural(len(back), "dependency", "dependencies"), plural(imports, "import", "imports"))
}

// Text prints a view as layers, the top one first.
func Text(v *arch.View, l *arch.Layers, color bool) string {
	var b strings.Builder
	dim, red, bold, reset := "", "", "", ""
	if color {
		dim, red, bold, reset = "\x1b[2m", "\x1b[31m", "\x1b[1m", "\x1b[0m"
	}
	tangled := map[int]bool{}
	for _, t := range l.Tangles {
		for _, i := range t {
			tangled[i] = true
		}
	}
	width := 0
	for _, n := range v.Nodes {
		if len(n.Label) > width {
			width = len(n.Label)
		}
	}
	for level := l.Height - 1; level >= 0; level-- {
		var row []int
		for i := range v.Nodes {
			if l.Level[i] == level {
				row = append(row, i)
			}
		}
		sort.Slice(row, func(a, b int) bool { return v.Nodes[row[a]].Lines > v.Nodes[row[b]].Lines })
		for k, i := range row {
			n := v.Nodes[i]
			mark := " "
			if tangled[i] {
				mark = red + "~" + reset
			}
			prefix := "    "
			if k == 0 {
				prefix = fmt.Sprintf("%s%3d%s ", dim, level+1, reset)
			}
			fmt.Fprintf(&b, "%s%s %s%-*s%s  %s%s%s\n", prefix, mark, bold, width, n.Label, reset, dim, plural(n.Files, "file", "files"), reset)
		}
	}
	back := Against(v, l)
	if len(back) > 0 {
		fmt.Fprintf(&b, "\n%sAgainst the layers%s\n", bold, reset)
		for _, e := range back {
			fmt.Fprintf(&b, "  %s%s -> %s%s  %s\n", red, v.Nodes[e.From].Label, v.Nodes[e.To].Label, reset, plural(e.Imports, "import", "imports"))
			for _, s := range e.Samples {
				fmt.Fprintf(&b, "      %s%s imports %s%s\n", dim, s[0], s[1], reset)
			}
			if e.Imports > len(e.Samples) {
				fmt.Fprintf(&b, "      %sand %d more%s\n", dim, e.Imports-len(e.Samples), reset)
			}
		}
	}
	return b.String()
}

// Mermaid writes a view as a Mermaid flowchart, the kind GitHub and GitLab
// draw inside a README or a comment. marks colours lines by index in
// v.Edges.
func Mermaid(v *arch.View, l *arch.Layers, marks map[int]string, fresh map[int]bool) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for i, n := range v.Nodes {
		fmt.Fprintf(&b, "  n%d[\"%s\"]\n", i, mermaidLabel.Replace(n.Label))
	}
	var red, green []string
	k := 0
	for i, e := range v.Edges {
		arrow := "-->"
		switch {
		case marks[i] == MarkCycle:
			arrow = "==>"
			red = append(red, fmt.Sprint(k))
		case marks[i] == MarkNew:
			arrow = "==>"
			green = append(green, fmt.Sprint(k))
		case l.Back[i]:
			arrow = "-.->"
			red = append(red, fmt.Sprint(k))
		}
		fmt.Fprintf(&b, "  n%d %s n%d\n", e.From, arrow, e.To)
		k++
	}
	if len(red) > 0 {
		fmt.Fprintf(&b, "  linkStyle %s stroke:#cf2e2e\n", strings.Join(red, ","))
	}
	if len(green) > 0 {
		fmt.Fprintf(&b, "  linkStyle %s stroke:#1a7f4b\n", strings.Join(green, ","))
	}
	var news []string
	for i := range v.Nodes {
		if fresh[i] {
			news = append(news, fmt.Sprintf("n%d", i))
		}
	}
	if len(news) > 0 {
		fmt.Fprintf(&b, "  classDef fresh stroke:#1a7f4b,stroke-width:2px\n  class %s fresh\n", strings.Join(news, ","))
	}
	return b.String()
}

// A component can be named after any directory. Keep a label on one
// line and inside its quotes, including in fenced Markdown.
var mermaidLabel = strings.NewReplacer(
	"#", "#35;", "\n", " ", "\r", " ", "\t", " ", "\"", "#34;",
	"<", "#60;", ">", "#62;", "&", "#38;", "`", "#96;", "\\", "#92;",
)
