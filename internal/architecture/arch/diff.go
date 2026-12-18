package arch

import (
	"sort"
	"strings"
)

// Kinds of facts a change can carry.
const (
	Cycle       = "cycle"       // a dependency that closes a cycle between components
	Dependency  = "dependency"  // a component depends on another for the first time
	Component   = "component"   // a component that did not exist
	Dropped     = "dropped"     // a dependency that is gone
	Untangled   = "untangled"   // a dependency that is gone, and a cycle with it
	Disappeared = "disappeared" // a component that is gone
)

// Fact is one thing a change does to the architecture.
type Fact struct {
	Commit    string `json:"commit,omitempty"`
	NewCaller bool   `json:"-"`
	NewTarget bool   `json:"-"`
	// ReturnSteps records the path back for both new and broken cycles.
	// A single commit may add or remove several links on the same path.
	ReturnSteps  []ReturnStep `json:"-"`
	FileExamples []string     `json:"-"`
	Kind         string       `json:"kind"`
	// Dir is the directory the fact happens in: From and To are two of its
	// parts. Depth counts how far below the root of the code it is, 0 for
	// the components the whole project is made of.
	Dir   string `json:"dir"`
	Depth int    `json:"depth"`
	From  string `json:"from"`
	To    string `json:"to,omitempty"`
	// Imports and Samples are the file imports the dependency is made of.
	Imports int         `json:"imports,omitempty"`
	Samples [][2]string `json:"samples,omitempty"`
	// Path is, for a cycle, the way back: from To down to From through
	// dependencies of the new code.
	Path []string `json:"path,omitempty"`
	// Tangled tells that From and To were already caught in a cycle
	// together before the change.
	Tangled bool `json:"tangled,omitempty"`
	// Spread lists the other parts of Dir that did not depend on To, even
	// indirectly, and now do because they depend on From.
	Spread []string `json:"spread,omitempty"`
	// Uses and UsedBy describe a new component.
	Uses   []string `json:"uses,omitempty"`
	UsedBy []string `json:"usedBy,omitempty"`
	// Files and Lines size a component that appeared or disappeared.
	Files int `json:"files,omitempty"`
	Lines int `json:"lines,omitempty"`
	// Local tells that the fact is between files of one directory, where
	// the file is the unit: the inside of a package rather than the shape
	// of the project.
	Local bool `json:"local,omitempty"`
}

// ReturnStep describes one hop from the target back to the caller.
type ReturnStep struct {
	From, To      string
	Before, After bool
}

type key struct{ dir, from, to string }

type carried struct {
	imports int
	samples [][2]string
}

// part names, among the parts of dir, the one a file belongs to.
func (m *Model) part(f File, dir string) string {
	if f.Dir == dir {
		if f.Module {
			return f.Path
		}
		return join(dir, Own)
	}
	rest := f.Dir
	if dir != "" {
		rest = f.Dir[len(dir)+1:]
	}
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	return join(dir, rest)
}

func common(a, b string) string {
	if a == b {
		return a
	}
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	n := 0
	for n < len(as) && n < len(bs) && as[n] == bs[n] {
		n++
	}
	return strings.Join(as[:n], "/")
}

// dependencies lists every dependency of the model once, in the deepest
// directory that holds both of its ends.
func (m *Model) dependencies() map[key]*carried {
	found := map[key]*carried{}
	for i, targets := range m.Out {
		from := m.Files[i]
		m.eachImport(i, targets, func(j int32) {
			to := m.Files[j]
			dir := common(from.Dir, to.Dir)
			a, b := m.part(from, dir), m.part(to, dir)
			if a == b {
				return
			}
			k := key{dir, a, b}
			c := found[k]
			if c == nil {
				c = &carried{}
				found[k] = c
			}
			c.imports++
			if len(c.samples) < sampleLimit {
				c.samples = append(c.samples, [2]string{from.Path, m.imported(j)})
			}
		})
	}
	return found
}

// Exists tells whether a part holds code in the model.
func (m *Model) Exists(id string) bool {
	if isOwn(id) {
		for _, i := range m.inDir[parent(id)] {
			if !m.Files[i].Module {
				return true
			}
		}
		return false
	}
	if _, ok := m.index[id]; ok {
		return true
	}
	return m.count[id] > 0
}

func (m *Model) sizeOf(id string) (files, lines int) {
	if i, ok := m.index[id]; ok {
		return 1, m.Files[i].Lines
	}
	if isOwn(id) {
		for _, i := range m.inDir[parent(id)] {
			files++
			lines += m.Files[i].Lines
		}
		return
	}
	return m.count[id], m.lines[id]
}

// Diff lists what changed in the architecture between two revisions: the
// facts first that deserve a look, then the others, each in the directory
// where it happens.
func Diff(base, head *Model) []Fact {
	before, after := base.dependencies(), head.dependencies()
	dirs := map[string]bool{}
	for k := range after {
		if _, ok := before[k]; !ok {
			dirs[k.dir] = true
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			dirs[k.dir] = true
		}
	}
	// A directory whose parts came or went matters even when no
	// dependency moved.
	for _, m := range []*Model{base, head} {
		other := base
		if m == base {
			other = head
		}
		for _, f := range m.Files {
			if _, ok := other.index[f.Path]; ok {
				continue
			}
			for d := f.Dir; ; d = parent(d) {
				if other.Has(d) || d == "" {
					dirs[d] = true
					break
				}
			}
		}
	}
	root := head.Root()
	var facts []Fact
	sorted := make([]string, 0, len(dirs))
	for d := range dirs {
		sorted = append(sorted, d)
	}
	sort.Strings(sorted)
	for _, dir := range sorted {
		if dir != "" && !base.Has(dir) {
			continue // inside a component that is new as a whole
		}
		if !head.Has(dir) {
			continue // inside a component that is gone as a whole
		}
		facts = append(facts, diffDir(dir, relativeDepth(dir, root), base, head, before, after)...)
	}
	for i := range facts {
		f := &facts[i]
		_, fromFile := head.index[f.From]
		if !fromFile {
			_, fromFile = base.index[f.From]
		}
		_, toFile := head.index[f.To]
		if !toFile {
			_, toFile = base.index[f.To]
		}
		f.Local = fromFile && (toFile || f.To == "")
		if f.Kind == Component {
			f.Uses, f.UsedBy = head.around(f.Dir, f.From)
			f.FileExamples = head.examples(f.From)
		} else if f.Kind == Disappeared {
			f.FileExamples = base.examples(f.From)
		}
	}
	sort.SliceStable(facts, func(i, j int) bool {
		a, b := facts[i], facts[j]
		if a.Local != b.Local {
			return !a.Local
		}
		if rank(a.Kind) != rank(b.Kind) {
			return rank(a.Kind) < rank(b.Kind)
		}
		if a.Depth != b.Depth {
			return a.Depth < b.Depth
		}
		if a.Dir != b.Dir {
			return a.Dir < b.Dir
		}
		if a.From != b.From {
			return a.From < b.From
		}
		return a.To < b.To
	})
	return facts
}

// Files are ordered by repository path. Stop after three examples.
func (m *Model) examples(id string) []string {
	if _, ok := m.index[id]; ok {
		return []string{id}
	}
	if isOwn(id) {
		var paths []string
		for _, i := range m.inDir[parent(id)] {
			if !m.Files[i].Module {
				paths = append(paths, m.Files[i].Path)
			}
			if len(paths) == 3 {
				break
			}
		}
		return paths
	}
	prefix := id + "/"
	start := sort.Search(len(m.Files), func(i int) bool { return m.Files[i].Path >= prefix })
	var paths []string
	for _, f := range m.Files[start:] {
		if !strings.HasPrefix(f.Path, prefix) || len(paths) == 3 {
			break
		}
		paths = append(paths, f.Path)
	}
	return paths
}

// around lists what a part of dir depends on and what depends on it,
// wherever that is in the project: a sibling is named as such, anything
// further by the component both sides part at.
func (m *Model) around(dir, id string) (uses, usedBy []string) {
	inside := func(f File) bool {
		if f.Path == id {
			return true
		}
		if isOwn(id) {
			return f.Dir == parent(id) && !f.Module
		}
		return f.Dir == id || strings.HasPrefix(f.Dir, id+"/")
	}
	name := func(f File) string {
		meet := common(dir, f.Dir)
		return m.part(f, meet)
	}
	out, in := map[string]bool{}, map[string]bool{}
	for i, targets := range m.Out {
		from := m.Files[i]
		for _, j := range targets {
			to := m.Files[j]
			a, b := inside(from), inside(to)
			if a && !b {
				out[name(to)] = true
			} else if b && !a {
				in[name(from)] = true
			}
		}
	}
	for n := range out {
		uses = append(uses, n)
	}
	for n := range in {
		usedBy = append(usedBy, n)
	}
	sort.Strings(uses)
	sort.Strings(usedBy)
	return uses, usedBy
}

func rank(kind string) int {
	switch kind {
	case Cycle:
		return 0
	case Dependency:
		return 1
	case Component:
		return 2
	case Untangled:
		return 3
	case Dropped:
		return 4
	}
	return 5
}

func relativeDepth(dir, root string) int {
	if dir == root || dir == "" || !strings.HasPrefix(dir, root) {
		return 0
	}
	if root == "" {
		return depth(dir)
	}
	return depth(dir) - depth(root)
}

func diffDir(dir string, level int, base, head *Model, before, after map[key]*carried) []Fact {
	ids := map[string]int{}
	var names []string
	id := func(name string) int {
		i, ok := ids[name]
		if !ok {
			i = len(names)
			ids[name] = i
			names = append(names, name)
		}
		return i
	}
	for _, m := range []*Model{base, head} {
		for _, i := range m.inDir[dir] {
			id(m.part(m.Files[i], dir))
		}
		for _, c := range m.children[dir] {
			id(c)
		}
	}
	sort.Strings(names)
	for i, name := range names {
		ids[name] = i
	}
	graph := func(deps map[key]*carried) [][]int {
		out := make([][]int, len(names))
		for k := range deps {
			if k.dir == dir {
				out[ids[k.from]] = append(out[ids[k.from]], ids[k.to])
			}
		}
		for i := range out {
			sort.Ints(out[i])
		}
		return out
	}
	outBefore, outAfter := graph(before), graph(after)
	steps := func(route []int) []ReturnStep {
		var result []ReturnStep
		for i := 1; i < len(route); i++ {
			k := key{dir, names[route[i-1]], names[route[i]]}
			result = append(result, ReturnStep{k.from, k.to, before[k] != nil, after[k] != nil})
		}
		return result
	}
	groupBefore, _ := components(len(names), outBefore)
	groupAfter, _ := components(len(names), outAfter)

	var facts []Fact
	fresh := map[string]*Fact{}
	for _, name := range names {
		was, is := base.Exists(name), head.Exists(name)
		switch {
		case is && !was:
			files, lines := head.sizeOf(name)
			fresh[name] = &Fact{Kind: Component, Dir: dir, Depth: level, From: name, Files: files, Lines: lines}
		case was && !is:
			files, lines := base.sizeOf(name)
			facts = append(facts, Fact{Kind: Disappeared, Dir: dir, Depth: level, From: name, Files: files, Lines: lines})
		}
	}
	var added []key
	for k := range after {
		if _, ok := before[k]; !ok && k.dir == dir {
			added = append(added, k)
		}
	}
	sort.Slice(added, func(i, j int) bool {
		if added[i].from != added[j].from {
			return added[i].from < added[j].from
		}
		return added[i].to < added[j].to
	})
	for _, k := range added {
		a, b := ids[k.from], ids[k.to]
		c := after[k]
		existed := fresh[k.from] == nil && fresh[k.to] == nil
		tangled := existed && groupBefore[a] == groupBefore[b]
		fact := Fact{Dir: dir, Depth: level, From: k.from, To: k.to, Imports: c.imports, Samples: c.samples, Tangled: tangled}
		switch {
		case groupAfter[a] == groupAfter[b] && !tangled:
			fact.Kind = Cycle
			fact.NewCaller, fact.NewTarget = fresh[k.from] != nil, fresh[k.to] != nil
			route := shortest(outAfter, b, a)
			fact.ReturnSteps = steps(route)
			for _, n := range route {
				fact.Path = append(fact.Path, names[n])
			}
		case existed:
			fact.Kind = Dependency
			was, is := reaching(outBefore, b), reaching(outAfter, b)
			for n := range is {
				if !was[n] && n != a && n != b {
					fact.Spread = append(fact.Spread, names[n])
				}
			}
			sort.Strings(fact.Spread)
		default:
			continue // told with the new component
		}
		facts = append(facts, fact)
	}
	for _, name := range names {
		if f := fresh[name]; f != nil {
			facts = append(facts, *f)
		}
	}
	for k, c := range before {
		if _, ok := after[k]; ok || k.dir != dir {
			continue
		}
		if !head.Exists(k.from) || !head.Exists(k.to) {
			continue
		}
		a, b := ids[k.from], ids[k.to]
		fact := Fact{Kind: Dropped, Dir: dir, Depth: level, From: k.from, To: k.to, Imports: c.imports, Samples: c.samples}
		if groupBefore[a] == groupBefore[b] && groupAfter[a] != groupAfter[b] {
			fact.Kind = Untangled
			fact.ReturnSteps = steps(shortest(outBefore, b, a))
		}
		facts = append(facts, fact)
	}
	return facts
}

// shortest finds the shortest way from one node to another, both ends
// included; nil when there is none.
func shortest(out [][]int, from, to int) []int {
	prev := make([]int, len(out))
	for i := range prev {
		prev[i] = -1
	}
	prev[from] = from
	queue := []int{from}
	for len(queue) > 0 {
		a := queue[0]
		queue = queue[1:]
		if a == to {
			var way []int
			for n := to; ; n = prev[n] {
				way = append([]int{n}, way...)
				if n == from {
					return way
				}
			}
		}
		for _, b := range out[a] {
			if prev[b] < 0 {
				prev[b] = a
				queue = append(queue, b)
			}
		}
	}
	return nil
}

// reaching lists the nodes that depend on a node, directly or not.
func reaching(out [][]int, target int) map[int]bool {
	in := make([][]int, len(out))
	for a, targets := range out {
		for _, b := range targets {
			in[b] = append(in[b], a)
		}
	}
	seen := map[int]bool{}
	queue := []int{target}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, a := range in[n] {
			if !seen[a] {
				seen[a] = true
				queue = append(queue, a)
			}
		}
	}
	return seen
}
