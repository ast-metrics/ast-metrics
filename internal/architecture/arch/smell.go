package arch

import (
	"fmt"
	"sort"
	"strings"
)

// The architecture smells a view is searched for, under the names research
// gave them. The first four are those of Arcan (Arcelli Fontana et al.),
// read at the level of components; the last is one of the anti-patterns of
// Mo, Cai, Kazman et al. ("Architecture Anti-patterns", TSE 2019), read
// from the files and their history.
const (
	Cyclic            = "cyclic dependency"
	Hub               = "hub-like dependency"
	UnstableDep       = "unstable dependency"
	God               = "god component"
	UnstableInterface = "unstable interface"
)

// Smell is one finding: what it is called, where it is, and what it means
// in a sentence.
type Smell struct {
	Kind string `json:"kind"`
	// Node is the component it is found in, and Others those it involves.
	Node   int   `json:"node"`
	Others []int `json:"others,omitempty"`
	// Path is the file, for a smell of a file.
	Path string `json:"path,omitempty"`
	Text string `json:"text"`
	// Note is the fact behind it, in a few words, for a list.
	Note string `json:"note"`
}

// Thresholds, each from the paper that defines the smell.
const (
	// unstableShare: a component smells when more than 30% of what it
	// depends on is less stable than itself (Arcan).
	unstableShare = 30
	// interfaceImpact: a file is an interface worth the name with more
	// than ten files depending on it, and unstable when more than ten of
	// them changed with it more than twice (Mo et al.).
	interfaceImpact = 10
	interfaceChange = 2
	// godMinimum: a view of a few components has no outlier to speak of.
	godMinimum = 8
)

// Smells searches a view for architecture smells, the most serious first.
func (v *View) Smells(l *Layers) []Smell {
	n := len(v.Nodes)
	var found []Smell
	name := func(i int) string { return v.Nodes[i].Label }
	names := func(ids []int, max int) string {
		var out []string
		for k, i := range ids {
			if k == max {
				out = append(out, fmt.Sprintf("%d more", len(ids)-max))
				break
			}
			out = append(out, name(i))
		}
		return join2(out)
	}

	// Cyclic dependency: components that depend on each other.
	for _, tangle := range l.Tangles {
		ids := append([]int(nil), tangle...)
		sort.Slice(ids, func(a, b int) bool { return v.Nodes[ids[a]].Lines > v.Nodes[ids[b]].Lines })
		found = append(found, Smell{Kind: Cyclic, Node: ids[0], Others: ids[1:],
			Note: plural(len(ids), "component", "components"),
			Text: fmt.Sprintf("%s depend on each other in a cycle: none of them can be changed, tested or reused alone.", names(ids, 4))})
	}

	// Fan-in and fan-out, in components.
	in, out := make([][]int, n), make([][]int, n)
	for _, e := range v.Edges {
		out[e.From] = append(out[e.From], e.To)
		in[e.To] = append(in[e.To], e.From)
	}
	median := func(of [][]int) float64 {
		var sizes []int
		for i := range of {
			if len(in[i])+len(out[i]) > 0 {
				sizes = append(sizes, len(of[i]))
			}
		}
		if len(sizes) == 0 {
			return 0
		}
		sort.Ints(sizes)
		if len(sizes)%2 == 1 {
			return float64(sizes[len(sizes)/2])
		}
		return float64(sizes[len(sizes)/2-1]+sizes[len(sizes)/2]) / 2
	}
	// Hub-like dependency: more users and more dependencies than the
	// median, in balance (their difference under a quarter of their sum).
	medianIn, medianOut := median(in), median(out)
	for i := 0; i < n; i++ {
		a, b := len(in[i]), len(out[i])
		gap := a - b
		if gap < 0 {
			gap = -gap
		}
		if float64(a) > medianIn && float64(b) > medianOut && 4*gap < a+b && a+b >= 6 {
			found = append(found, Smell{Kind: Hub, Node: i,
				Note: fmt.Sprintf("used by %d · uses %d", a, b),
				Text: fmt.Sprintf("%s is a hub: %d components use it and it uses %d. Much of what happens in the project passes through it, so it is hard to change and hard to replace.", name(i), a, b)})
		}
	}

	// Unstable dependency: Martin's instability is the share of a
	// component's ties that are dependencies of its own, I = Ce / (Ca + Ce);
	// a component should depend on those more stable than itself.
	instability := make([]float64, n)
	for i := 0; i < n; i++ {
		if ties := len(in[i]) + len(out[i]); ties > 0 {
			instability[i] = float64(len(out[i])) / float64(ties)
		}
	}
	for i := 0; i < n; i++ {
		var less []int
		for _, to := range out[i] {
			if instability[to] > instability[i] {
				less = append(less, to)
			}
		}
		// A component a single other relies on has nobody to protect yet.
		if len(in[i]) < 2 || len(less) == 0 || 100*len(less) <= unstableShare*len(out[i]) {
			continue
		}
		sort.Slice(less, func(a, b int) bool { return instability[less[a]] > instability[less[b]] })
		found = append(found, Smell{Kind: UnstableDep, Node: i, Others: less,
			Note: "rests on " + brief(v, less),
			Text: fmt.Sprintf("%s depends on %s, which %s more easily than it does. %s on %s and would feel it.", name(i), names(less, 3), map[bool]string{true: "changes", false: "change"}[len(less) == 1], capital(plural(len(in[i]), "component relies", "components rely")), name(i))})
	}

	// God component: far larger than the others, an outlier of the sizes
	// of the view (above the third quartile by more than 1.5 times the
	// spread of the middle half).
	if n >= godMinimum {
		sizes := make([]int, n)
		total := 0
		for i, node := range v.Nodes {
			sizes[i] = node.Lines
			total += node.Lines
		}
		sort.Ints(sizes)
		q1, q3 := sizes[n/4], sizes[3*n/4]
		fence := float64(q3) + 1.5*float64(q3-q1)
		for i, node := range v.Nodes {
			if float64(node.Lines) > fence && total > 0 && 100*node.Lines >= 20*total {
				found = append(found, Smell{Kind: God, Node: i,
					Note: fmt.Sprintf("%d%% of the code", 100*node.Lines/total),
					Text: fmt.Sprintf("%s holds %d%% of the code, far above the others: it is doing the work of several.", name(i), 100*node.Lines/total)})
			}
		}
	}

	found = append(found, v.unstableInterfaces()...)
	return found
}

// unstableInterfaces finds the files many others depend on that keep
// changing, their dependents changing with them.
func (v *View) unstableInterfaces() []Smell {
	m := v.model
	if m == nil || len(m.changes) == 0 {
		return nil
	}
	users := m.users()
	// The commits of every file, as indexes into the changes, large
	// commits set aside as for what changes together.
	commits := make([][]int32, len(m.Files))
	for k, change := range m.changes {
		if len(change.Files) > changesetLimit {
			continue
		}
		for _, path := range change.Files {
			if i, ok := m.index[path]; ok {
				commits[i] = append(commits[i], int32(k))
			}
		}
	}
	shared := func(a, b []int32) int {
		count := 0
		for i, j := 0, 0; i < len(a) && j < len(b); {
			switch {
			case a[i] == b[j]:
				count++
				i++
				j++
			case a[i] < b[j]:
				i++
			default:
				j++
			}
		}
		return count
	}
	var found []Smell
	for f := range m.Files {
		o := v.owner[f]
		if o < 0 || len(users[f]) <= interfaceImpact || len(commits[f]) <= interfaceChange {
			continue
		}
		following := 0
		for _, user := range users[f] {
			if shared(commits[f], commits[user]) > interfaceChange {
				following++
			}
		}
		if following > interfaceImpact {
			found = append(found, Smell{Kind: UnstableInterface, Node: o, Path: m.Files[f].Path,
				Note: fmt.Sprintf("%d users · %d changed with it", len(users[f]), following),
				Text: fmt.Sprintf("%s is imported by %d files, and %d of them changed with it more than twice over the year: what it promises keeps moving.", m.Files[f].Path[strings.LastIndexByte(m.Files[f].Path, '/')+1:], len(users[f]), following)})
		}
	}
	sort.Slice(found, func(a, b int) bool { return found[a].Path < found[b].Path })
	return found
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// join2 writes a list the way a sentence does: a, b and c.
func join2(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// brief names the first of some components by the last part of its name,
// and counts the others.
func brief(v *View, ids []int) string {
	label := v.Nodes[ids[0]].Label
	label = label[strings.LastIndexByte(label, '/')+1:]
	if len(ids) > 1 {
		return fmt.Sprintf("%s and %d more", label, len(ids)-1)
	}
	return label
}
