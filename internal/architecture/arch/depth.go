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

// Propagation is the share of the code, in percent, a change to a file can
// reach on average: the files that depend on it, directly or not, itself
// included. It is the propagation cost of MacCormack, Rusnak and Baldwin,
// read from the files. The answer is -1 when the model was not studied or
// is too large.
func (m *Model) Propagation() float64 {
	n := len(m.Files)
	if !m.studied || n == 0 || n > closureLimit {
		return -1
	}
	out := make([][]int, n)
	for i, targets := range m.Out {
		for _, j := range targets {
			out[i] = append(out[i], int(j))
		}
	}
	// Tarjan gives the groups of files that import each other with those
	// they depend on first: what a group reaches is itself and what its
	// dependencies reach.
	group, groups := components(n, out)
	words := (n + 63) / 64
	reach := make([][]uint64, len(groups))
	total := 0
	for g, members := range groups {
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
		for _, word := range set {
			reached += bits.OnesCount64(word)
		}
		total += reached * len(members)
	}
	return 100 * float64(total) / float64(n) / float64(n)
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
	v.activity(portraits)
}

// activity reads the commits of a studied model: who changes a component,
// and what changes with it.
func (v *View) activity(portraits []Portrait) {
	m := v.model
	n := len(v.Nodes)
	authors := make([]map[string]int, n)
	shared, revisions := map[[2]int]int{}, make([]int, n)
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
