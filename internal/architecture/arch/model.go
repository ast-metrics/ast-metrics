// Package arch turns a file graph into an architecture: components, the
// dependencies between them, the layers those dependencies draw and the
// tangles that break them.
//
// Nothing is inferred. A component is a directory, the unit the team itself
// chose, and every directory is a small architecture of its own children.
// An import between two files belongs to exactly one of them: the deepest
// directory that holds both ends.
package arch

import (
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

// sampleLimit is how many imports are kept as evidence of a dependency.
const sampleLimit = 5

// Own names, among the children of a directory, the files that sit directly
// in it.
const Own = "."

// Root is how the top directory of the project is written: alone for the package
// that sits there, and followed by a star for its own files.
const Root = "./"

// File is a source file kept in the model.
type File struct {
	Path  string
	Dir   string
	Lines int
	// Module tells that the file is a unit of design by itself, as in
	// Python, Rust or TypeScript. Elsewhere the unit is the directory: a Go
	// package, a Java or PHP namespace.
	Module bool
}

// Model is the code of one revision.
type Model struct {
	Files []File
	// Out lists, per file, the files it imports, as indexes into Files.
	Out [][]int32
	// Libs lists, per file, what it imports from outside the project.
	Libs  [][]string
	index map[string]int
	// lines and count are the size of every directory, subdirectories
	// included; children its immediate subdirectories holding code; own
	// tells whether files sit directly in it.
	lines    map[string]int
	count    map[string]int
	children map[string][]string
	own      map[string]bool
	inDir    map[string][]int
	// Skipped counts what was left out.
	Tests, Generated, Data int
	// left counts, per directory, the files left out under it: generated
	// or vendored, data, tests.
	left map[string][3]int
	// studied tells a model whose views say more than the map: see Study.
	studied bool
	changes []Change
	// revisions counts the commits of every file, and hard its complexity.
	revisions, hard []int
	reverse         sync.Once
	// Stale lists the paths the instructions for coding assistants name
	// and the project does not hold.
	Stale []Stale
	// Rework is how much of what the last year wrote was rewritten within
	// two weeks; nil when it was not read.
	Rework *Rework
	// Drift tells the rules pasted for assistants that the code left behind.
	Drift []Drift
	// telling counts, per file, the lines that say something, copied
	// those that exist elsewhere too, and runs where each copy is.
	telling, copied []int
	// numbers gives, per file, the line each line that says something is
	// written on.
	numbers [][]int32
	// twice marks, per file, the lines that say something and exist
	// elsewhere.
	twice   [][]bool
	runs    [][]spot
	closing sync.Once
	closed  *closure
	in      [][]int32
}

var fileIsModule = map[string]bool{"Python": true, "Rust": true, "Rattle": true, "TypeScript": true}

var testMarkers = []string{
	"/test/", "/tests/", "/testing/", "/__tests__/", "/spec/", "/specs/", "/testdata/", "/fixtures/", "/Fixtures/", "/Tests/", "/Test/",
	"/e2e/", "/benches/", "/bench/", "/benchmarks/", "/examples/", "/example/", "/samples/", "/mocks/", "/__mocks__/", "/src/test/", "/integration-tests/", "/integration/", "/sample/", "/fuzz/", "/demo/", "/demos/", "/playground/",
}

var testSuffixes = []string{
	"_test.go", "_test.py", "_test.rs", "Test.php", "Test.java", "Tests.java", "Tests.cs", "Test.cs", "IT.java",
	".spec.ts", ".test.ts", ".spec.tsx", ".test.tsx", ".e2e-spec.ts", "_test.cc", "_test.cpp", "conftest.py",
	"_test.rb", "_spec.rb",
}

var generatedMarkers = []string{
	"/vendor/", "/docs/", "/doc/", "/third_party/", "/third-party/", "/node_modules/", "/dist/", "/build/", "/target/", "/generated/", "/gen/", "/migrations/", "/Migrations/",
}

// dataMarkers are directories that hold tables rather than code, and
// templateSuffixes files whose dependencies are not written as imports.
var dataMarkers = []string{"/Resources/data/", "/resources/data/", "/lang/", "/locales/", "/locale/", "/translations/", "/i18n/"}

var templateSuffixes = []string{".blade.php", ".html.php", ".phtml"}

// dataLines is the size from which a file that imports nothing and that
// nothing imports is taken for a table of data.
const dataLines = 200

var generatedSuffixes = []string{".pb.go", ".gen.go", "_gen.go", ".generated.cs", ".g.cs", ".Designer.cs", ".d.ts", "_pb2.py", "_pb2_grpc.py", ".min.js"}

// IsTest tells a test, a fixture or an example from its path.
func IsTest(rel string) bool {
	anchored := "/" + rel
	for _, m := range testMarkers {
		if strings.Contains(anchored, m) {
			return true
		}
	}
	for _, segment := range strings.Split(path.Dir(rel), "/") {
		if strings.HasPrefix(segment, "tests-") || strings.HasPrefix(segment, "test-") || strings.HasSuffix(segment, "-tests") || strings.HasSuffix(segment, "-test") {
			return true
		}
	}
	// The Go toolchain builds nothing under a directory whose name starts
	// with an underscore: that is where a project keeps its examples.
	if strings.HasSuffix(rel, ".go") && strings.Contains(anchored, "/_") {
		return true
	}
	base := path.Base(rel)
	for _, s := range testSuffixes {
		if strings.HasSuffix(base, s) {
			return true
		}
	}
	return strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py")
}

// IsGenerated tells what is not the project's own code from its path:
// vendored or generated files, documentation, hidden directories.
func IsGenerated(rel string) bool {
	anchored := "/" + rel
	if strings.Contains(anchored, "/.") {
		return true
	}
	for _, m := range generatedMarkers {
		if strings.Contains(anchored, m) {
			return true
		}
	}
	for _, s := range generatedSuffixes {
		if strings.HasSuffix(rel, s) {
			return true
		}
	}
	return isTooling(path.Base(rel))
}

// toolingFiles are the scripts that build, package or check a project:
// they are not part of what it is made of.
var toolingFiles = map[string]bool{
	"noxfile.py": true, "setup.py": true, "hatch_build.py": true, "fabfile.py": true, "tasks.py": true, "build.rs": true,
}

// toolingStems are the configuration files of JavaScript tools, whatever
// the extension they are written with.
var toolingStems = []string{"gulpfile.", "Gruntfile.", "gruntfile."}

func isTooling(base string) bool {
	if toolingFiles[base] {
		return true
	}
	for _, stem := range toolingStems {
		if strings.HasPrefix(base, stem) {
			return true
		}
	}
	// vite.config.ts, jest.config.js, eslint.config.mjs and their kind.
	for _, extension := range []string{".js", ".ts", ".mjs", ".cjs", ".mts", ".cts"} {
		if strings.HasSuffix(base, ".config"+extension) {
			return true
		}
	}
	return false
}

func isData(rooted string) bool {
	for _, marker := range dataMarkers {
		if strings.Contains(rooted, marker) {
			return true
		}
	}
	for _, suffix := range templateSuffixes {
		if strings.HasSuffix(rooted, suffix) {
			return true
		}
	}
	return false
}

// Options tunes Build.
type Options struct {
	// Tests keeps test files in the model. They are left out by default: a
	// test may depend on anything, and that says nothing of the design.
	Tests bool
}

// Build keeps the production code of a graph.
func Build(g *codegraph.Graph, opts Options) *Model {
	m := &Model{index: map[string]int{}, lines: map[string]int{}, count: map[string]int{}, children: map[string][]string{}, own: map[string]bool{}, inDir: map[string][]int{}}
	imported := map[string]bool{}
	for _, targets := range g.Imports {
		for _, to := range targets {
			imported[to] = true
		}
	}
	for _, f := range g.Files {
		if IsGenerated(f.Path) {
			m.Generated++
			m.leave(f.Path, 0)
			continue
		}
		if isData("/"+f.Path) || f.Lines >= dataLines && !imported[f.Path] && len(g.Imports[f.Path]) == 0 && len(g.Libraries[f.Path]) == 0 {
			m.Data++
			m.leave(f.Path, 1)
			continue
		}
		if !opts.Tests && (f.Test || IsTest(f.Path)) {
			m.Tests++
			m.leave(f.Path, 2)
			continue
		}
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = ""
		}
		m.index[f.Path] = len(m.Files)
		m.Files = append(m.Files, File{Path: f.Path, Dir: dir, Lines: f.Lines, Module: fileIsModule[f.Language]})
		m.inDir[dir] = append(m.inDir[dir], len(m.Files)-1)
	}
	m.Out = make([][]int32, len(m.Files))
	m.Libs = make([][]string, len(m.Files))
	for i, f := range m.Files {
		m.Libs[i] = g.Libraries[f.Path]
	}
	for from, targets := range g.Imports {
		i, ok := m.index[from]
		if !ok {
			continue
		}
		for _, to := range targets {
			if j, ok := m.index[to]; ok && j != i {
				m.Out[i] = append(m.Out[i], int32(j))
			}
		}
	}
	seen := map[string]bool{}
	for _, f := range m.Files {
		m.own[f.Dir] = true
		for d := f.Dir; ; d = parent(d) {
			m.lines[d] += f.Lines
			m.count[d]++
			if d == "" {
				break
			}
			if !seen[d] {
				seen[d] = true
				p := parent(d)
				m.children[p] = append(m.children[p], d)
			}
		}
	}
	for d := range m.children {
		sort.Strings(m.children[d])
	}
	return m
}

func parent(dir string) string {
	if i := strings.LastIndexByte(dir, '/'); i >= 0 {
		return dir[:i]
	}
	return ""
}

func depth(dir string) int {
	if dir == "" {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

// Has tells whether a directory holds code.
func (m *Model) Has(dir string) bool { return m.count[dir] > 0 }

// Holds tells whether a file, by its path, is one of the model's.
func (m *Model) Holds(path string) bool { _, ok := m.index[path]; return ok }

// Lines is the size of a directory, subdirectories included.
func (m *Model) Lines(dir string) int { return m.lines[dir] }

// Count is the number of files of a directory, subdirectories included.
func (m *Model) Count(dir string) int { return m.count[dir] }

// Settle walks down a directory while it is a mere wrapper: no file of its
// own and a single subdirectory, like src/ or org/acme/.
func (m *Model) Settle(dir string) string {
	for !m.own[dir] && len(m.children[dir]) == 1 {
		dir = m.children[dir][0]
	}
	return dir
}

// Root is where the architecture starts: the first directory that holds
// more than one thing.
func (m *Model) Root() string { return m.Settle("") }

// Parts lists what a directory is made of: its subdirectories, wrappers
// walked through, and Own when files sit directly in it.
func (m *Model) Parts(dir string) []string {
	var parts []string
	grouped := false
	for _, i := range m.inDir[dir] {
		if m.Files[i].Module {
			parts = append(parts, m.Files[i].Path)
		} else if !grouped && len(m.children[dir]) > 0 {
			grouped = true
			parts = append(parts, join(dir, Own))
		}
	}
	for _, c := range m.children[dir] {
		parts = append(parts, m.Settle(c))
	}
	return parts
}

func join(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// Node is a component of a view.
type Node struct {
	// ID is the directory, or the directory followed by /. for the files
	// that sit directly in it.
	ID    string
	Label string
	Lines int
	Files int
	// Parts counts what the component is made of, 0 when it cannot be opened.
	Parts int
}

// Edge is a dependency between two components of a view.
type Edge struct {
	From, To int
	// Imports counts the file to file imports the dependency is made of.
	Imports int
	// Samples are a few of those imports, importing file then imported file.
	Samples [][2]string
}

// View is a set of components and the dependencies between them.
type View struct {
	// Dir is the directory every component belongs to.
	Dir   string
	Nodes []Node
	Edges []Edge
	// owner tells, per file of the model, the node it belongs to, or -1.
	owner []int
	model *Model
}

// Cover builds the view of a set of components. A file belongs to the
// deepest component above it; the files no component covers are left out.
func (m *Model) Cover(dir string, ids []string) *View {
	v := &View{Dir: dir, model: m}
	at := map[string]int{}
	for _, id := range ids {
		n := Node{ID: id, Label: Label(dir, id)}
		if !isOwn(id) && m.count[id] > 0 {
			n.Parts = len(m.Parts(id))
			if n.Parts < 2 {
				n.Parts = 0
			}
		}
		at[id] = len(v.Nodes)
		v.Nodes = append(v.Nodes, n)
	}
	owner := make([]int, len(m.Files))
	byDir := map[string]int{}
	for i, f := range m.Files {
		o, ok := at[f.Path]
		if !ok {
			o, ok = byDir[f.Dir]
		}
		if !ok {
			o = -1
			if n, found := at[join(f.Dir, Own)]; found {
				o = n
			} else {
				for d := f.Dir; ; d = parent(d) {
					if n, found := at[d]; found {
						o = n
						break
					}
					if d == "" {
						break
					}
				}
			}
			byDir[f.Dir] = o
		}
		owner[i] = o
	}
	return m.link(v, owner)
}

// Group builds the view of components that are sets of files rather than
// directories: the layers a project declares by rule, to compare with. of
// names the component of a file, or nothing for a file left out.
func (m *Model) Group(names []string, of func(path string) string) *View {
	v := &View{model: m}
	at := map[string]int{}
	for _, name := range names {
		at[name] = len(v.Nodes)
		v.Nodes = append(v.Nodes, Node{ID: name, Label: name})
	}
	owner := make([]int, len(m.Files))
	for i, f := range m.Files {
		owner[i] = -1
		if o, found := at[of(f.Path)]; found {
			owner[i] = o
		}
	}
	return m.link(v, owner)
}

// link gives a view its sizes and the dependencies between its components,
// from the component each file belongs to.
func (m *Model) link(v *View, owner []int) *View {
	for i, f := range m.Files {
		if o := owner[i]; o >= 0 {
			v.Nodes[o].Lines += f.Lines
			v.Nodes[o].Files++
		}
	}
	v.owner = owner
	found := map[[2]int]*Edge{}
	for i, targets := range m.Out {
		a := owner[i]
		if a < 0 {
			continue
		}
		m.eachImport(i, targets, func(j int32) {
			b := owner[j]
			if b < 0 || b == a {
				return
			}
			e := found[[2]int{a, b}]
			if e == nil {
				e = &Edge{From: a, To: b}
				found[[2]int{a, b}] = e
			}
			e.Imports++
			if len(e.Samples) < sampleLimit {
				e.Samples = append(e.Samples, [2]string{m.Files[i].Path, m.imported(j)})
			}
		})
	}
	for _, e := range found {
		v.Edges = append(v.Edges, *e)
	}
	sort.Slice(v.Edges, func(i, j int) bool {
		if v.Edges[i].From != v.Edges[j].From {
			return v.Edges[i].From < v.Edges[j].From
		}
		return v.Edges[i].To < v.Edges[j].To
	})
	return v
}

// eachImport walks the imports of a file, one per import statement as far
// as can be told. Where the unit is the directory, importing a package
// resolves to every file of it: only the first is walked.
func (m *Model) eachImport(from int, targets []int32, visit func(int32)) {
	var seen map[string]bool
	for _, j := range targets {
		if !m.Files[j].Module {
			if seen == nil {
				seen = map[string]bool{}
			}
			if seen[m.Files[j].Dir] {
				continue
			}
			seen[m.Files[j].Dir] = true
		}
		visit(j)
	}
}

// imported names what an import points at: the file where the file is the
// unit, the directory where a package is imported as a whole.
func (m *Model) imported(j int32) string {
	if f := m.Files[j]; !f.Module {
		if f.Dir == "" || f.Dir == "." {
			return Root
		}
		return f.Dir
	}
	return m.Files[j].Path
}

func isOwn(id string) bool { return id == Own || strings.HasSuffix(id, "/"+Own) }

// Label names a part the way it reads inside its directory.
func Label(dir, id string) string {
	l := id
	if dir != "" {
		l = strings.TrimPrefix(id, dir+"/")
	}
	if isOwn(l) {
		if own := parent(id); own != "" && own != dir {
			return strings.TrimPrefix(own, dir+"/") + "/*"
		} else if own != "" {
			return path.Base(own) + "/*"
		}
		return Root + "*"
	}
	return l
}

// Inside is the view of what a directory is made of.
func (m *Model) Inside(dir string) *View { return m.Cover(dir, m.Parts(dir)) }

// Map is the view of the whole code in at most budget components. It
// starts from the parts of the root and keeps opening the largest
// component that can be opened, so the picture is detailed where the code
// is and stays coarse elsewhere.
func (m *Model) Map(dir string, budget int) *View {
	dir = m.Settle(dir)
	ids := m.Parts(dir)
	if len(ids) == 0 {
		ids = []string{dir}
	}
	closed := map[string]bool{}
	for {
		best := -1
		for i, id := range ids {
			if closed[id] || isOwn(id) {
				continue
			}
			parts := m.Parts(id)
			limit := budget
			if m.lines[id]*2 > m.lines[dir] {
				// A component that holds most of the code is opened even
				// when the picture gets crowded: closed, it would say nothing.
				limit = budget * 4
			}
			if len(parts) < 2 || len(ids)-1+len(parts) > limit {
				closed[id] = true
				continue
			}
			if best < 0 || m.lines[id] > m.lines[ids[best]] {
				best = i
			}
		}
		if best < 0 {
			break
		}
		// A component is worth opening while it weighs in the picture.
		total := 0
		for _, id := range ids {
			total += m.size(id)
		}
		if len(ids) >= 6 && m.lines[ids[best]]*100 < total*12 {
			break
		}
		parts := m.Parts(ids[best])
		next := append([]string{}, ids[:best]...)
		next = append(next, parts...)
		next = append(next, ids[best+1:]...)
		ids = next
	}
	ids = m.undrawer(dir, ids, budget*5)
	sort.Strings(ids)
	return m.Cover(dir, ids)
}

// undrawer opens the components that are caught in a cycle only because
// of what was put together in them. Go's internal/ holds packages that
// have nothing to do with each other: closed, it imports half the project
// and half the project imports it, and the map would tell of a cycle no
// package is part of. A directory is such a drawer when none of its parts,
// taken apart, depends on something that depends on it. A directory whose
// parts stay caught is left closed: the cycle is its own.
func (m *Model) undrawer(dir string, ids []string, most int) []string {
	for {
		view := m.Cover(dir, ids)
		var caught []string
		for _, tangle := range view.Layers().Tangles {
			for _, node := range tangle {
				caught = append(caught, view.Nodes[node].ID)
			}
		}
		sort.Slice(caught, func(i, j int) bool { return m.lines[caught[i]] > m.lines[caught[j]] })
		opened := false
		for _, id := range caught {
			if isOwn(id) {
				continue
			}
			parts := m.Parts(id)
			if len(parts) < 2 || len(ids)-1+len(parts) > most {
				continue
			}
			trial := make([]string, 0, len(ids)-1+len(parts))
			for _, other := range ids {
				if other != id {
					trial = append(trial, other)
				}
			}
			trial = append(trial, parts...)
			apart := m.Cover(dir, trial)
			free := map[string]bool{}
			for _, part := range parts {
				free[part] = true
			}
			for _, tangle := range apart.Layers().Tangles {
				for _, node := range tangle {
					if free[apart.Nodes[node].ID] {
						free = nil
					}
				}
			}
			if free != nil {
				ids, opened = trial, true
				break
			}
		}
		if !opened {
			return ids
		}
	}
}

func (m *Model) size(id string) int {
	if isOwn(id) {
		n := 0
		for _, i := range m.inDir[parent(id)] {
			n += m.Files[i].Lines
		}
		return n
	}
	if i, ok := m.index[id]; ok {
		return m.Files[i].Lines
	}
	return m.lines[id]
}

// Layers is the order the dependencies of a view draw.
type Layers struct {
	// Level of each node: 0 depends on nothing in the view, and a node sits
	// one level above the highest thing it depends on, the dependencies
	// listed in Back set aside.
	Level []int
	// Group of each node: nodes that depend on each other, directly or not,
	// share a group.
	Group []int
	// Tangles are the groups of more than one node, each sorted.
	Tangles [][]int
	// Back holds the indexes, in View.Edges, of the dependencies that run
	// against the layers. Without them every tangle is gone, and no lighter
	// set of dependencies does that.
	Back   map[int]bool
	Height int
}

// exactLimit is the size up to which the lightest way out of a tangle is
// searched exhaustively.
const exactLimit = 16

// Layers levels a view. Components caught in a cycle cannot be ordered as
// they are: among the dependencies that tie them, the lightest set whose
// removal orders them again is found, counted in imports, and those
// dependencies are reported as running against the layers.
func (v *View) Layers() *Layers {
	n := len(v.Nodes)
	out := make([][]int, n)
	for _, e := range v.Edges {
		out[e.From] = append(out[e.From], e.To)
	}
	group, groups := components(n, out)
	l := &Layers{Level: make([]int, n), Group: group, Back: map[int]bool{}}
	rank := make([]int, n)
	for _, members := range groups {
		if len(members) < 2 {
			continue
		}
		sorted := append([]int{}, members...)
		sort.Ints(sorted)
		l.Tangles = append(l.Tangles, sorted)
		for position, node := range v.order(sorted) {
			rank[node] = position
		}
	}
	sort.Slice(l.Tangles, func(i, j int) bool { return l.Tangles[i][0] < l.Tangles[j][0] })
	kept := make([][]int, n)
	for i, e := range v.Edges {
		if group[e.From] == group[e.To] && rank[e.To] > rank[e.From] {
			l.Back[i] = true
			continue
		}
		kept[e.From] = append(kept[e.From], e.To)
	}
	// What is left has no cycle: a node is levelled once everything it
	// depends on is.
	state := make([]int8, n)
	var visit func(int) int
	visit = func(a int) int {
		if state[a] == 2 {
			return l.Level[a]
		}
		state[a] = 1
		level := 0
		for _, b := range kept[a] {
			if state[b] == 1 {
				continue
			}
			if lb := visit(b) + 1; lb > level {
				level = lb
			}
		}
		l.Level[a] = level
		state[a] = 2
		return level
	}
	for i := 0; i < n; i++ {
		if visit(i)+1 > l.Height {
			l.Height = visit(i) + 1
		}
	}
	return l
}

// order ranks the nodes of a tangle, dependencies first, so that the
// imports left pointing upward weigh as little as possible.
func (v *View) order(nodes []int) []int {
	k := len(nodes)
	at := map[int]int{}
	for i, node := range nodes {
		at[node] = i
	}
	w := make([][]int, k)
	for i := range w {
		w[i] = make([]int, k)
	}
	for _, e := range v.Edges {
		a, okA := at[e.From]
		b, okB := at[e.To]
		if okA && okB {
			w[a][b] = e.Imports
		}
	}
	var seq []int
	if k <= exactLimit {
		seq = orderExact(w)
	} else {
		seq = orderGreedy(w)
	}
	result := make([]int, k)
	for i, local := range seq {
		result[i] = nodes[local]
	}
	return result
}

// orderExact tries every order, one subset at a time: the cost of placing a
// node next only depends on which nodes are already below it.
func orderExact(w [][]int) []int {
	k := len(w)
	full := 1<<k - 1
	const inf = int(^uint(0) >> 1)
	cost := make([]int, full+1)
	last := make([]int8, full+1)
	for s := 1; s <= full; s++ {
		cost[s] = inf
	}
	for s := 0; s < full; s++ {
		if cost[s] == inf {
			continue
		}
		for a := 0; a < k; a++ {
			if s&(1<<a) != 0 {
				continue
			}
			// a is placed above s: what it imports outside s points upward.
			c := cost[s]
			for b := 0; b < k; b++ {
				if b != a && s&(1<<b) == 0 {
					c += w[a][b]
				}
			}
			if next := s | 1<<a; c < cost[next] {
				cost[next] = c
				last[next] = int8(a)
			}
		}
	}
	seq := make([]int, k)
	for s, i := full, k-1; s != 0; i-- {
		seq[i] = int(last[s])
		s &^= 1 << last[s]
	}
	return seq
}

// orderGreedy places first, again and again, the node that would leave the
// least pointing upward, then swaps neighbours while it helps.
func orderGreedy(w [][]int) []int {
	k := len(w)
	placed := make([]bool, k)
	var seq []int
	for len(seq) < k {
		best, bestCost := -1, 0
		for a := 0; a < k; a++ {
			if placed[a] {
				continue
			}
			c := 0
			for b := 0; b < k; b++ {
				if b != a && !placed[b] {
					c += w[a][b] - w[b][a]
				}
			}
			if best < 0 || c < bestCost {
				best, bestCost = a, c
			}
		}
		placed[best] = true
		seq = append(seq, best)
	}
	// Then each node in turn is moved to the place where the least points
	// upward, until no move helps.
	total := func(order []int) int {
		c := 0
		for i, lo := range order {
			for _, hi := range order[i+1:] {
				c += w[lo][hi]
			}
		}
		return c
	}
	best := total(seq)
	for improved, rounds := true, 0; improved && rounds < 30; rounds++ {
		improved = false
		for node := 0; node < k; node++ {
			from := 0
			for seq[from] != node {
				from++
			}
			// Sliding the node one place at a time changes the cost by the
			// two dependencies between it and the neighbour it passes.
			cost, bestCost, bestAt := best, best, from
			for i := from; i+1 < k; i++ {
				other := seq[i+1]
				cost += w[other][node] - w[node][other]
				if cost < bestCost {
					bestCost, bestAt = cost, i+1
				}
			}
			cost = best
			for i := from; i > 0; i-- {
				other := seq[i-1]
				cost += w[node][other] - w[other][node]
				if cost < bestCost {
					bestCost, bestAt = cost, i-1
				}
			}
			if bestAt != from {
				moved := append([]int{}, seq[:from]...)
				moved = append(moved, seq[from+1:]...)
				seq = append(moved[:bestAt], append([]int{node}, moved[bestAt:]...)...)
				best = bestCost
				improved = true
			}
		}
	}
	return seq
}

// components finds the strongly connected components of a graph (Tarjan,
// iterative). They come out in reverse topological order: a component
// after every component it reaches.
func components(n int, out [][]int) (group []int, groups [][]int) {
	group = make([]int, n)
	index := make([]int, n)
	low := make([]int, n)
	on := make([]bool, n)
	for i := range index {
		index[i] = -1
		group[i] = -1
	}
	var stack []int
	next := 0
	type frame struct{ v, i int }
	for start := 0; start < n; start++ {
		if index[start] >= 0 {
			continue
		}
		work := []frame{{start, 0}}
		index[start], low[start] = next, next
		next++
		stack = append(stack, start)
		on[start] = true
		for len(work) > 0 {
			f := &work[len(work)-1]
			if f.i < len(out[f.v]) {
				w := out[f.v][f.i]
				f.i++
				if index[w] < 0 {
					index[w], low[w] = next, next
					next++
					stack = append(stack, w)
					on[w] = true
					work = append(work, frame{w, 0})
				} else if on[w] && index[w] < low[f.v] {
					low[f.v] = index[w]
				}
				continue
			}
			v := f.v
			work = work[:len(work)-1]
			if len(work) > 0 {
				if p := work[len(work)-1].v; low[v] < low[p] {
					low[p] = low[v]
				}
			}
			if low[v] == index[v] {
				var members []int
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					on[w] = false
					group[w] = len(groups)
					members = append(members, w)
					if w == v {
						break
					}
				}
				groups = append(groups, members)
			}
		}
	}
	return group, groups
}

// OwnerOf names the component of a view a file belongs to, or "" when the
// view does not cover it.
func (v *View) OwnerOf(path string) string {
	if v.model == nil {
		return ""
	}
	i, ok := v.model.index[path]
	if !ok || v.owner[i] < 0 {
		return ""
	}
	return v.Nodes[v.owner[i]].ID
}

// LinesOf gives the size of a file of the model, 0 when it holds no such file.
func (m *Model) LinesOf(path string) int {
	if i, ok := m.index[path]; ok {
		return m.Files[i].Lines
	}
	return 0
}

// Place strips, from the name of a component, the mark of the files that
// sit directly in a directory: what is left is the directory.
func Place(id string) string {
	if id == Own {
		return ""
	}
	return strings.TrimSuffix(id, "/"+Own)
}

func (m *Model) leave(file string, kind int) {
	if m.left == nil {
		m.left = map[string][3]int{}
	}
	for dir := path.Dir(file); dir != "." && dir != "/"; dir = path.Dir(dir) {
		n := m.left[dir]
		n[kind]++
		m.left[dir] = n
	}
}

// Left counts the files of a directory that were left out of the picture:
// generated or vendored code and migrations, data and templates, tests.
func (m *Model) Left(dir string) (generated, data, tests int) {
	n := m.left[dir]
	return n[0], n[1], n[2]
}

// Drift is a copy of the architecture rules, pasted in the instructions
// of a coding assistant, that the code has moved away from.
type Drift struct {
	File    string   `json:"file"`
	Line    int      `json:"line"`
	Changes []string `json:"changes"`
}

// Count is how many lines were written over a period, and how many of
// them were removed or changed within two weeks.
type Count struct {
	Written   int `json:"written"`
	Rewritten int `json:"rewritten"`
}

// Rework is what a year of commits says of how long what is written
// lasts: for the commits that name a coding assistant, for the others,
// and for each file by its path.
type Rework struct {
	Assisted Count            `json:"assisted"`
	Others   Count            `json:"others"`
	Files    map[string]Count `json:"-"`
}

// Stale is a path the instructions written for a coding assistant name and
// the project does not hold. An assistant follows what it is told before
// it follows the code: a path that is gone sends it looking for nothing, or
// writing the file again.
type Stale struct {
	// File is the instruction file, Line where it names Path.
	File string `json:"file"`
	Line int    `json:"line"`
	Path string `json:"path"`
}

// VisitFiles visits each visible file once, with indexes into Model.Files and View.Nodes.
func (v *View) VisitFiles(visit func(file, node int)) {
	for file, node := range v.owner {
		if node >= 0 {
			visit(file, node)
		}
	}
}
