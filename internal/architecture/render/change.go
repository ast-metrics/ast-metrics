package render

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
)

// Verdicts of a change, from the quietest to the loudest.
const (
	Unchanged = "unchanged" // the architecture is what it was
	Inside    = "inside"    // components changed inside, the map did not
	Reshaped  = "reshaped"  // the map changed
	Tangles   = "cycle"     // a cycle was closed between directories
)

// Change is what a revision does to the architecture of another.
type Change struct {
	Base, Head string
	Facts      []arch.Fact
	Model      *arch.Model
	// roles keeps, per directory, the role of each of its components.
	roles map[string]map[string]string
	// Map lists the components of the map of the project: a fact that
	// happens under one of them is the business of that component.
	Map []string
}

// Tiers sort facts by how far they reach.
const (
	onMap = iota
	inComponent
	inPackage
)

func (c *Change) tier(f arch.Fact) int {
	if f.Local {
		return inPackage
	}
	for _, id := range c.Map {
		if f.Dir == id || strings.HasPrefix(f.Dir, id+"/") {
			return inComponent
		}
	}
	return onMap
}

// Tier names how far a fact reaches: the map, a component, a package.
func (c *Change) Tier(f arch.Fact) string {
	return [...]string{"map", "component", "package"}[c.tier(f)]
}

// component names the component of the map a fact happens in.
func (c *Change) component(f arch.Fact) string {
	for _, id := range c.Map {
		if f.Dir == id || strings.HasPrefix(f.Dir, id+"/") {
			return id
		}
	}
	return f.Dir
}

func count(n int, one, many string) string { return plural(n, one, many) }

// Verdict sums a change up in one word and one sentence.
func (c *Change) Verdict() (string, string) {
	kinds := map[string]int{}
	cycles, inside, local, opened := 0, 0, 0, 0
	for _, f := range c.Facts {
		tier := c.tier(f)
		switch {
		case f.Kind == arch.Cycle && tier != inPackage:
			cycles++
		case tier == inPackage:
			local++
		case f.Kind == arch.Untangled:
			opened++
		case tier == inComponent:
			inside++
		default:
			kinds[f.Kind]++
		}
	}
	var parts []string
	for _, k := range []struct{ kind, one, many string }{
		{arch.Component, "new component", "new components"},
		{arch.Dependency, "first-time dependency", "first-time dependencies"},
		{arch.Dropped, "dependency removed", "dependencies removed"},
		{arch.Disappeared, "component removed", "components removed"},
	} {
		if kinds[k.kind] > 0 {
			parts = append(parts, count(kinds[k.kind], k.one, k.many))
		}
	}
	tail := ""
	if inside > 0 {
		tail = fmt.Sprintf(" %s inside components.", count(inside, "change", "changes"))
	}
	switch {
	case cycles > 0:
		s := fmt.Sprintf("This change closes %s.", count(cycles, "cycle", "cycles"))
		if len(parts) > 0 {
			s += " On the map: " + strings.Join(parts, ", ") + "."
		}
		return Tangles, s
	case opened > 0:
		s := fmt.Sprintf("This change untangles the code: %s gone.", count(opened, "cycle is", "cycles are"))
		if len(parts) > 0 {
			s += " On the map: " + strings.Join(parts, ", ") + "."
		}
		return Reshaped, s + tail
	case len(parts) > 0:
		return Reshaped, "This change redraws the map: " + strings.Join(parts, ", ") + "." + tail
	case inside > 0:
		return Inside, "The map is unchanged." + tail
	case local > 0:
		return Inside, "The architecture is unchanged. Imports moved between files of the same package."
	}
	return Unchanged, "The architecture is unchanged."
}

func where(f arch.Fact) string {
	if f.Dir == "" || f.Depth == 0 {
		return "top level"
	}
	return "in " + f.Dir
}

func name(f arch.Fact, id string) string { return arch.Label(f.Dir, id) }

// namer names the parts a fact is about. On the map they read as they do
// on the map, from the root of the code; inside a component, from the
// directory where the fact happens.
func (c *Change) namer(f arch.Fact) func(string) string {
	if c.tier(f) == onMap {
		root := c.Model.Root()
		return func(id string) string { return arch.Label(root, id) }
	}
	return func(id string) string { return arch.Label(f.Dir, id) }
}

func list(name func(string) string, ids []string, max int) string {
	var out []string
	for i, id := range ids {
		if i == max {
			out = append(out, fmt.Sprintf("%d more", len(ids)-max))
			break
		}
		out = append(out, name(id))
	}
	return strings.Join(out, ", ")
}

// Sentence tells a fact. tick wraps the names of components.
// role tells the part a component of a fact plays among its siblings after
// the change, as " (core)", or nothing when it cannot be told.
func (c *Change) role(f arch.Fact, id string) string {
	if c.Model == nil || id == "" {
		return ""
	}
	known, ok := c.roles[f.Dir]
	if !ok {
		known = map[string]string{}
		v := c.Model.Inside(f.Dir)
		for i, p := range v.Portraits(v.Layers()) {
			known[v.Nodes[i].ID] = p.Role
		}
		if c.roles == nil {
			c.roles = map[string]map[string]string{}
		}
		c.roles[f.Dir] = known
	}
	if known[id] == "" || known[id] == arch.Alone {
		return ""
	}
	return " (" + strings.ToLower(known[id]) + ")"
}

func (c *Change) Sentence(f arch.Fact, tick func(string) string) string {
	name := c.namer(f)
	from, to := tick(name(f.From)), tick(name(f.To))
	if f.Kind == arch.Cycle || f.Kind == arch.Dependency {
		from, to = from+c.role(f, f.From), to+c.role(f, f.To)
	}
	switch f.Kind {
	case arch.Cycle:
		var way []string
		for _, id := range f.Path {
			way = append(way, name(id))
		}
		way = append(way, name(f.To))
		if len(f.Path) == 2 {
			return fmt.Sprintf("%s now depends on %s, which already depended on it.", from, to)
		}
		return fmt.Sprintf("%s now depends on %s, and the way back exists: %s.", from, to, strings.Join(way, " -> "))
	case arch.Dependency:
		s := fmt.Sprintf("%s depends on %s for the first time.", from, to)
		if f.Tangled {
			s += " Both were already in the same cycle."
		}
		if n := len(f.Spread); n > 0 {
			s += fmt.Sprintf(" %s on %s through it: %s.", plural(n, "other component now depends", "other components now depend"), tick(name(f.To)), list(name, f.Spread, 4))
		}
		return s
	case arch.Component:
		s := fmt.Sprintf("%s is new (%s, %s).", from, plural(f.Files, "file", "files"), Size(f.Lines))
		if len(f.Uses) > 0 {
			s += " It uses " + list(name, f.Uses, 6) + "."
		}
		if len(f.UsedBy) > 0 {
			s += " Used by " + list(name, f.UsedBy, 6) + "."
		}
		if len(f.Uses)+len(f.UsedBy) == 0 {
			s += " Nothing uses it yet."
		}
		return s
	case arch.Untangled:
		return fmt.Sprintf("%s no longer depends on %s, and the cycle between them is gone.", from, to)
	case arch.Dropped:
		return fmt.Sprintf("%s no longer depends on %s.", from, to)
	case arch.Disappeared:
		return fmt.Sprintf("%s is gone (%s).", from, plural(f.Files, "file", "files"))
	}
	return ""
}

// digest tells, in a few words each, the facts of one component.
func (c *Change) digest(facts []arch.Fact) string {
	var arrows []string
	for _, f := range facts {
		switch f.Kind {
		case arch.Dependency:
			arrows = append(arrows, name(f, f.From)+" -> "+name(f, f.To))
		case arch.Component:
			arrows = append(arrows, "+ "+name(f, f.From))
		case arch.Dropped, arch.Untangled:
			arrows = append(arrows, name(f, f.From)+" -/-> "+name(f, f.To))
		case arch.Disappeared:
			arrows = append(arrows, "- "+name(f, f.From))
		}
	}
	if len(arrows) > 6 {
		arrows = append(arrows[:6], fmt.Sprintf("%d more", len(arrows)-6))
	}
	return strings.Join(arrows, ", ")
}

// sections sorts the facts for a reader: cycles, then the map, then each
// component, then the count of what stays inside packages.
func (c *Change) sections() (cycles, mapped []arch.Fact, inside map[string][]arch.Fact, order []string, local int) {
	inside = map[string][]arch.Fact{}
	for _, f := range c.Facts {
		tier := c.tier(f)
		switch {
		case tier == inPackage:
			local++
		case f.Kind == arch.Cycle:
			cycles = append(cycles, f)
		case tier == onMap:
			mapped = append(mapped, f)
		default:
			id := c.component(f)
			if len(inside[id]) == 0 {
				order = append(order, id)
			}
			inside[id] = append(inside[id], f)
		}
	}
	sort.Strings(order)
	return
}

// Text prints a change for a terminal.
func (c *Change) Text(color bool) string {
	dim, red, green, bold, reset := "", "", "", "", ""
	if color {
		dim, red, green, bold, reset = "\x1b[2m", "\x1b[31m", "\x1b[32m", "\x1b[1m", "\x1b[0m"
	}
	var b strings.Builder
	verdict, sentence := c.Verdict()
	tone := bold
	if verdict == Tangles {
		tone = bold + red
	}
	fmt.Fprintf(&b, "%s%s%s\n", tone, sentence, reset)
	tick := func(s string) string { return bold + s + reset }
	evidence := func(f arch.Fact) {
		for _, s := range f.Samples {
			fmt.Fprintf(&b, "       %s%s imports %s%s\n", dim, s[0], s[1], reset)
		}
		if f.Imports > len(f.Samples) {
			fmt.Fprintf(&b, "       %sand %d more%s\n", dim, f.Imports-len(f.Samples), reset)
		}
	}
	cycles, mapped, inside, order, local := c.sections()
	if len(cycles) > 0 {
		fmt.Fprintf(&b, "\n%sCycles closed%s\n", bold, reset)
		for _, f := range cycles {
			fmt.Fprintf(&b, " %s!%s %s", red, reset, c.Sentence(f, tick))
			if c.tier(f) != onMap {
				fmt.Fprintf(&b, "  %s%s%s", dim, where(f), reset)
			}
			b.WriteString("\n")
			evidence(f)
		}
	}
	if len(mapped) > 0 {
		fmt.Fprintf(&b, "\n%sOn the map%s\n", bold, reset)
		for _, f := range mapped {
			mark := " "
			if f.Kind == arch.Untangled {
				mark = green + "+" + reset
			}
			fmt.Fprintf(&b, " %s %s\n", mark, c.Sentence(f, tick))
			if f.Kind == arch.Dependency {
				evidence(f)
			}
		}
	}
	if len(order) > 0 {
		fmt.Fprintf(&b, "\n%sInside components%s\n", bold, reset)
		width := 0
		for _, id := range order {
			if len(id) > width {
				width = len(id)
			}
		}
		for _, id := range order {
			fmt.Fprintf(&b, "   %-*s  %s%s%s\n", width, id, dim, c.digest(inside[id]), reset)
		}
	}
	if local > 0 && verdict != Inside {
		fmt.Fprintf(&b, "\n%sInside packages: %s between files.%s\n", dim, plural(local, "change", "changes"), reset)
	}
	return b.String()
}

// Focus draws the part of a directory a set of facts is about: the
// components they name, as they stand after the change.
func (c *Change) Focus(dir string) (*arch.View, *arch.Layers, map[int]string, map[int]bool) {
	want := map[string]bool{}
	marks := map[[2]string]string{}
	fresh := map[string]bool{}
	for _, f := range c.Facts {
		if f.Dir != dir || f.Local {
			continue
		}
		if c.tier(f) != onMap && f.Kind != arch.Cycle {
			continue
		}
		switch f.Kind {
		case arch.Cycle:
			want[f.From], want[f.To] = true, true
			for _, id := range f.Path {
				want[id] = true
			}
			marks[[2]string{f.From, f.To}] = MarkCycle
		case arch.Dependency:
			want[f.From], want[f.To] = true, true
			marks[[2]string{f.From, f.To}] = MarkNew
		case arch.Component:
			want[f.From] = true
			fresh[f.From] = true
			for _, lists := range [][]string{f.Uses, f.UsedBy} {
				for i, id := range lists {
					if i < 4 && c.Model.Has(id) {
						want[id] = true
					}
				}
			}
		}
	}
	if len(want) < 2 {
		return nil, nil, nil, nil
	}
	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	v := c.Model.Cover(dir, ids)
	l := v.Layers()
	lineMarks := map[int]string{}
	for i, e := range v.Edges {
		pair := [2]string{v.Nodes[e.From].ID, v.Nodes[e.To].ID}
		if m, ok := marks[pair]; ok {
			lineMarks[i] = m
		} else if fresh[pair[0]] || fresh[pair[1]] {
			lineMarks[i] = MarkNew
		}
	}
	boxMarks := map[int]bool{}
	for i, n := range v.Nodes {
		if fresh[n.ID] {
			boxMarks[i] = true
		}
	}
	return v, l, lineMarks, boxMarks
}

// Markdown writes a change as a comment for a pull request: the verdict,
// the facts, and a picture of each place of the map that changed.
func (c *Change) Markdown() string {
	var b strings.Builder
	verdict, sentence := c.Verdict()
	if verdict == Tangles {
		sentence = "⚠️ " + sentence
	}
	fmt.Fprintf(&b, "### %s\n", sentence)
	tick := func(s string) string { return "`" + s + "`" }
	evidence := func(f arch.Fact) {
		for i, s := range f.Samples {
			if i == 3 {
				break
			}
			fmt.Fprintf(&b, "  - `%s` imports `%s`\n", s[0], s[1])
		}
		if f.Imports > 3 {
			fmt.Fprintf(&b, "  - and %d more\n", f.Imports-3)
		}
	}
	cycles, mapped, inside, order, local := c.sections()
	if len(cycles) > 0 {
		b.WriteString("\n**Cycles closed**\n\n")
		for _, f := range cycles {
			fmt.Fprintf(&b, "- %s", c.Sentence(f, tick))
			if c.tier(f) != onMap {
				fmt.Fprintf(&b, " _%s_", where(f))
			}
			b.WriteString("\n")
			evidence(f)
		}
	}
	if len(mapped) > 0 {
		b.WriteString("\n**On the map**\n\n")
		for _, f := range mapped {
			fmt.Fprintf(&b, "- %s\n", c.Sentence(f, tick))
			if f.Kind == arch.Dependency {
				evidence(f)
			}
		}
	}
	seen := map[string]bool{}
	pictures := 0
	for _, f := range append(append([]arch.Fact{}, cycles...), mapped...) {
		if seen[f.Dir] || pictures == 3 {
			continue
		}
		seen[f.Dir] = true
		v, l, marks, fresh := c.Focus(f.Dir)
		if v == nil || len(v.Nodes) > 14 {
			continue
		}
		pictures++
		title := "The top level"
		if f.Dir != "" {
			title = "`" + f.Dir + "`"
		}
		fmt.Fprintf(&b, "\n%s after this change:\n\n```mermaid\n%s```\n", title, Mermaid(v, l, marks, fresh))
	}
	if len(order) > 0 {
		b.WriteString("\n<details><summary>Inside components</summary>\n\n")
		for _, id := range order {
			fmt.Fprintf(&b, "- `%s`: %s\n", id, c.digest(inside[id]))
		}
		b.WriteString("\n</details>\n")
	}
	if local > 0 && verdict != Inside {
		fmt.Fprintf(&b, "\n<sub>Inside packages: %s between files.</sub>\n", plural(local, "change", "changes"))
	}
	return b.String()
}
