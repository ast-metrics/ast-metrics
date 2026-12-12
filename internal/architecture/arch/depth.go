package arch

import (
	"math/bits"
	"sort"
	"strings"
)

// Change is one commit: who made it, and the files it touched.
type Change struct {
	Author string
	Files  []string
	// Assisted tells a commit that names a coding assistant as its author
	// or co-author.
	Assisted bool
}

// Together is a component that changes in the same commits as another.
type Together struct {
	With int `json:"with"`
	// Commits counts the commits that touched both, and Degree is their
	// share, in percent, of the commits each of the two had on average.
	Commits int `json:"commits"`
	Degree  int `json:"degree"`
	// Linked tells whether one imports the other. Two components that
	// change together without it depend on each other in a way the code
	// does not say.
	Linked bool `json:"linked,omitempty"`
}

// Coupling thresholds, the defaults of code-maat, the reference for reading
// a history this way: a commit of more than thirty files says nothing
// of what belongs together and is set aside, and a handful of commits says
// nothing either. The degree is the commits two components share over the
// commits each had on average.
const (
	changesetLimit = 30
	sharedAtLeast  = 5
	degreeAtLeast  = 30
	togetherLimit  = 4
	// closureLimit caps the number of files the cost of a change is
	// computed over: its memory grows with their square.
	closureLimit = 20000
)

// Study gives a model the commits of the period its views are to tell: a
// model that was studied says, of every component, how far a change to it
// reaches, who changes it, and what changes with it.
func (m *Model) Study(changes []Change) {
	m.studied, m.changes = true, changes
	m.revisions = make([]int, len(m.Files))
	for _, change := range changes {
		for _, path := range change.Files {
			if i, ok := m.index[path]; ok {
				m.revisions[i]++
			}
		}
	}
}

// Weigh tells a model how hard each of its files is to read: the cognitive
// complexity of its functions, added up. With the commits of Study, it is
// what a hotspot is read from.
func (m *Model) Weigh(complexity map[string]int) {
	m.hard = make([]int, len(m.Files))
	for path, score := range complexity {
		if i, ok := m.index[path]; ok {
			m.hard[i] = score
		}
	}
}

// Hot is a file that changes often and is hard to read.
type Hot struct {
	Path string `json:"path"`
	// Node is the component of the view the file belongs to.
	Node       int `json:"node"`
	Commits    int `json:"commits"`
	Complexity int `json:"complexity"`
}

// A hotspot is worth telling when the file changed about once every two
// months, and holds more complexity than one function should.
const (
	hotCommits    = 6
	hotComplexity = 15
)

// Hotspots lists the files of a view where frequent change meets
// complexity, the first being where making the code simpler pays back the
// soonest. The order is that of Tornhill's hotspot analysis: the product
// of how often a file changes and how complex it is.
func (v *View) Hotspots(limit int) []Hot {
	m := v.model
	if m == nil || m.revisions == nil || m.hard == nil {
		return nil
	}
	var found []Hot
	for i, f := range m.Files {
		if o := v.owner[i]; o >= 0 && m.revisions[i] >= hotCommits && m.hard[i] >= hotComplexity {
			found = append(found, Hot{Path: f.Path, Node: o, Commits: m.revisions[i], Complexity: m.hard[i]})
		}
	}
	sort.Slice(found, func(a, b int) bool {
		x, y := found[a].Commits*found[a].Complexity, found[b].Commits*found[b].Complexity
		if x != y {
			return x > y
		}
		return found[a].Path < found[b].Path
	})
	if len(found) > limit {
		found = found[:limit]
	}
	return found
}

// users lists, per file, the files that import it.
func (m *Model) users() [][]int32 {
	m.reverse.Do(func() {
		m.in = make([][]int32, len(m.Files))
		for i, targets := range m.Out {
			for _, j := range targets {
				m.in[j] = append(m.in[j], int32(i))
			}
		}
	})
	return m.in
}

// closure is what the files of a model reach through every chain of
// imports: the visibility matrix of MacCormack, Rusnak and Baldwin, an
// element always reaching itself.
type closure struct {
	// group names, per file, the set of files that all reach each other it
	// belongs to, and sizes how many files each set holds.
	group []int
	sizes []int
	// out counts, per file, the files it reaches (its visibility fan-out)
	// and in the files that reach it (its visibility fan-in).
	out, in []int
	// cost is the propagation cost: the share of the matrix that is filled.
	cost float64
}

// reached computes the closure of a studied model, once; nil when the
// model was not studied or is too large.
func (m *Model) reached() *closure {
	m.closing.Do(func() {
		n := len(m.Files)
		if !m.studied || n == 0 || n > closureLimit {
			return
		}
		out := make([][]int, n)
		for i, targets := range m.Out {
			for _, j := range targets {
				out[i] = append(out[i], int(j))
			}
		}
		// Tarjan gives the groups of files that import each other with
		// those they depend on first: what a group reaches is itself and
		// what its dependencies reach.
		group, groups := components(n, out)
		c := &closure{group: group, sizes: make([]int, len(groups)), out: make([]int, n), in: make([]int, n)}
		words := (n + 63) / 64
		reach := make([][]uint64, len(groups))
		total := 0
		for g, members := range groups {
			c.sizes[g] = len(members)
			set := make([]uint64, words)
			for _, f := range members {
				set[f/64] |= 1 << (f % 64)
			}
			for _, f := range members {
				for _, to := range out[f] {
					if other := group[to]; other != g {
						for w, bitsOf := range reach[other] {
							set[w] |= bitsOf
						}
					}
				}
			}
			reach[g] = set
			reached := 0
			for w, word := range set {
				reached += bits.OnesCount64(word)
				for ; word != 0; word &= word - 1 {
					c.in[w*64+bits.TrailingZeros64(word)] += len(members)
				}
			}
			for _, f := range members {
				c.out[f] = reached
			}
			total += reached * len(members)
		}
		c.cost = 100 * float64(total) / float64(n) / float64(n)
		m.closed = c
	})
	return m.closed
}

// Propagation is the share of the code, in percent, a change to a file can
// reach on average: the files that depend on it, directly or not, itself
// included. It is the propagation cost of MacCormack, Rusnak and Baldwin,
// read from the files. The answer is -1 when the model was not studied or
// is too large.
func (m *Model) Propagation() float64 {
	if c := m.reached(); c != nil {
		return c.cost
	}
	return -1
}

// The shapes an architecture takes, after MacCormack, Rusnak and Baldwin
// ("Hidden Structure", 2012): what tells them apart is the largest group
// of files that all depend on each other, the core.
const (
	CorePeriphery = "core-periphery"
	Borderline    = "borderline core-periphery"
	MultiCore     = "multi-core"
	Hierarchical  = "hierarchical"
)

// Shape is the hidden structure of a project.
type Shape struct {
	Kind string `json:"kind"`
	// Core counts the files of the largest group that all depend on each
	// other, and Share what part of the files that is, in percent.
	Core  int     `json:"core"`
	Share float64 `json:"share"`
	// Shared counts the files outside the core that as much of the project
	// depends on, Control those that depend on as much, and Periphery the
	// others.
	Shared    int `json:"shared"`
	Control   int `json:"control"`
	Periphery int `json:"periphery"`
	// Holds lists the components of the view that hold the core, the one
	// holding the most first.
	Holds []Held `json:"holds,omitempty"`
}

// Held is a component and the files of the core it holds.
type Held struct {
	Node  int `json:"node"`
	Files int `json:"files"`
}

// Shape tells the hidden structure of the project a view belongs to, with
// the paper's own thresholds: under 4% of the files the core is none and
// the system is hierarchical; a core less than one and a half times the
// next group makes it multi-core; above 6% it is core-periphery, and
// borderline in between. It returns nil for a model that was not studied.
func (v *View) Shape() *Shape {
	m := v.model
	if m == nil {
		return nil
	}
	c := m.reached()
	if c == nil {
		return nil
	}
	first, second := -1, -1
	for g, size := range c.sizes {
		switch {
		case first < 0 || size > c.sizes[first]:
			first, second = g, first
		case second < 0 || size > c.sizes[second]:
			second = g
		}
	}
	n := len(m.Files)
	s := &Shape{Core: c.sizes[first], Share: 100 * float64(c.sizes[first]) / float64(n)}
	switch {
	case s.Share < 4 || s.Core < 2:
		s.Kind = Hierarchical
	case second >= 0 && 2*s.Core < 3*c.sizes[second]:
		s.Kind = MultiCore
	case s.Share > 6:
		s.Kind = CorePeriphery
	default:
		s.Kind = Borderline
	}
	if s.Core < 2 {
		s.Core, s.Share = 0, 0
		return s
	}
	hierarchical := s.Kind == Hierarchical
	// Every file of the core reaches the same files and is reached by the
	// same: the others are told by how they compare with it.
	in, out := 0, 0
	held := map[int]int{}
	for f := range m.Files {
		if c.group[f] == first {
			in, out = c.in[f], c.out[f]
			if o := v.owner[f]; o >= 0 {
				held[o]++
			}
		}
	}
	// Without a core there is nothing to compare the other files with.
	if hierarchical {
		in, out = len(m.Files)+1, len(m.Files)+1
	}
	for f := range m.Files {
		switch {
		case hierarchical:
		case c.group[f] == first:
		case c.in[f] >= in && c.out[f] < out:
			s.Shared++
		case c.in[f] < in && c.out[f] >= out:
			s.Control++
		default:
			s.Periphery++
		}
	}
	for node, files := range held {
		s.Holds = append(s.Holds, Held{Node: node, Files: files})
	}
	sort.Slice(s.Holds, func(a, b int) bool {
		if s.Holds[a].Files != s.Holds[b].Files {
			return s.Holds[a].Files > s.Holds[b].Files
		}
		return s.Holds[a].Node < s.Holds[b].Node
	})
	return s
}

// depth adds to the portraits of a view what a studied model can tell.
func (v *View) depth(portraits []Portrait) {
	m := v.model
	if m == nil {
		return
	}
	n := len(v.Nodes)
	// The surface: the files of a component the others import.
	open := make([]bool, len(m.Files))
	for i, targets := range m.Out {
		a := v.owner[i]
		if a < 0 {
			continue
		}
		for _, j := range targets {
			if b := v.owner[j]; b >= 0 && b != a && !open[j] {
				open[j] = true
				portraits[b].Surface++
			}
		}
	}
	if !m.studied {
		return
	}
	// The reach of a change: the lines of the rest of the project that
	// depend on the component, directly or not, whatever the layers say.
	users, lines := m.users(), 0
	for _, f := range m.Files {
		lines += f.Lines
	}
	mark, stack := make([]int, len(m.Files)), []int32(nil)
	for node := 0; node < n; node++ {
		stack = stack[:0]
		for i := range m.Files {
			if v.owner[i] == node {
				mark[i] = node + 1
				stack = append(stack, int32(i))
			}
		}
		reached := 0
		for len(stack) > 0 {
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, user := range users[f] {
				if mark[user] != node+1 {
					mark[user] = node + 1
					reached += m.Files[user].Lines
					stack = append(stack, user)
				}
			}
		}
		if rest := lines - v.Nodes[node].Lines; rest > 0 {
			portraits[node].Touches = (100*reached + rest/2) / rest
		}
	}
	// And the other way: the lines of the rest of the project the
	// component stands on, directly or not. It is what has to be known, by
	// a person or by a coding assistant, to change it with confidence.
	for i := range mark {
		mark[i] = 0
	}
	for node := 0; node < n; node++ {
		stack = stack[:0]
		for i := range m.Files {
			if v.owner[i] == node {
				mark[i] = node + 1
				stack = append(stack, int32(i))
			}
		}
		reached := 0
		for len(stack) > 0 {
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, used := range m.Out[f] {
				if mark[used] != node+1 {
					mark[used] = node + 1
					reached += m.Files[used].Lines
					stack = append(stack, used)
				}
			}
		}
		if rest := lines - v.Nodes[node].Lines; rest > 0 {
			portraits[node].StandsOn = (100*reached + rest/2) / rest
			portraits[node].StandsOnLines = reached
		}
	}
	v.activity(portraits)
}

// activity reads the commits of a studied model: who changes a component,
// and what changes with it.
func (v *View) activity(portraits []Portrait) {
	m := v.model
	n := len(v.Nodes)
	authors := make([]map[string]int, n)
	shared, revisions := map[[2]int]int{}, make([]int, n)
	assisted := make([]int, n)
	// A commit counts for a component whatever it touches there: the
	// templates, migrations and tests the map leaves out change with the
	// code, and that is what is being read. Such a file belongs to the
	// component of the nearest directory that holds code.
	home := map[string]int{}
	for i, f := range m.Files {
		o := v.owner[i]
		if o < 0 {
			continue
		}
		// Every directory between the file and the place of its component
		// is the component's: database/migrations, which holds no code,
		// belongs with database/seeders to database.
		place := Place(v.Nodes[o].ID)
		for dir := f.Dir; ; dir = parent(dir) {
			if _, known := home[dir]; known {
				break
			}
			home[dir] = o
			if dir == place || dir == "" || !strings.HasPrefix(dir, place+"/") {
				break
			}
		}
	}
	for _, change := range m.changes {
		touched := map[int]bool{}
		for _, path := range change.Files {
			if i, ok := m.index[path]; ok {
				if o := v.owner[i]; o >= 0 {
					touched[o] = true
				}
				continue
			}
			for dir := parent(path); ; dir = parent(dir) {
				if o, ok := home[dir]; ok {
					touched[o] = true
					break
				}
				if dir == "" {
					break
				}
			}
		}
		for o := range touched {
			if authors[o] == nil {
				authors[o] = map[string]int{}
			}
			authors[o][change.Author]++
			portraits[o].Commits++
			if change.Assisted {
				assisted[o]++
			}
		}
		if len(change.Files) > changesetLimit {
			continue
		}
		for o := range touched {
			revisions[o]++
		}
		for a := range touched {
			for b := range touched {
				if a < b {
					shared[[2]int{a, b}]++
				}
			}
		}
	}
	if m.Rework != nil {
		for i, f := range m.Files {
			if o := v.owner[i]; o >= 0 {
				count := m.Rework.Files[f.Path]
				portraits[o].Written += count.Written
				portraits[o].Rewritten += count.Rewritten
			}
		}
	}
	for o, by := range authors {
		p := &portraits[o]
		p.Authors = len(by)
		for name, commits := range by {
			if commits > by[p.Lead] || commits == by[p.Lead] && name < p.Lead {
				p.Lead = name
			}
		}
		if p.Commits > 0 {
			p.LeadShare = 100 * by[p.Lead] / p.Commits
			p.Assisted = (100*assisted[o] + p.Commits/2) / p.Commits
		}
	}
	linked := map[[2]int]bool{}
	for _, e := range v.Edges {
		linked[[2]int{e.From, e.To}], linked[[2]int{e.To, e.From}] = true, true
	}
	for pair, commits := range shared {
		a, b := pair[0], pair[1]
		degree := 200 * commits / (revisions[a] + revisions[b])
		if commits < sharedAtLeast || degree < degreeAtLeast {
			continue
		}
		portraits[a].Together = append(portraits[a].Together, Together{With: b, Commits: commits, Degree: degree, Linked: linked[pair]})
		portraits[b].Together = append(portraits[b].Together, Together{With: a, Commits: commits, Degree: degree, Linked: linked[pair]})
	}
	for o := range portraits {
		t := portraits[o].Together
		sort.Slice(t, func(x, y int) bool {
			if t[x].Degree != t[y].Degree {
				return t[x].Degree > t[y].Degree
			}
			return t[x].With < t[y].With
		})
		if len(t) > togetherLimit {
			portraits[o].Together = t[:togetherLimit]
		}
	}
}
