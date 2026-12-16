package cribelo

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/review"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"google.golang.org/protobuf/proto"
)

// A Fact is something about the change that a reader cannot see in the diff
// and can check in a minute: a dependency that did not exist, a cycle, a
// clone left behind, a signature that callers rely on. Facts are not
// predictions; each one is true by construction of the graphs it comes from,
// and says so plainly.
type Fact struct {
	// Kind is one of cycle, signature, history, coverage, dependency,
	// library, clone, api, cochange, knowledge.
	Kind string `json:"kind"`
	// Path is the changed file the fact is about.
	Path string `json:"path"`
	// Text is the fact in one sentence.
	Text string `json:"text"`
	// Files are the other files involved, when any.
	Files []string `json:"files,omitempty"`
	// marked is the sentence with its identifiers and paths between
	// backticks, for Markdown.
	marked string
}

// newFact builds a fact from a sentence whose identifiers and paths are set
// between backticks: Text is the plain sentence, Markdown the marked one.
func newFact(kind, path string, files []string, marked string) Fact {
	return Fact{Kind: kind, Path: path, Files: files, Text: plain(marked), marked: marked}
}

// Markdown is the fact with its identifiers and paths as code.
func (f Fact) Markdown() string {
	if f.marked != "" {
		return f.marked
	}
	return f.Text
}

const (
	FactCycle      = "cycle"
	FactDependency = "dependency"
	FactLibrary    = "library"
	FactClone      = "clone"
	FactSignature  = "signature"
	FactAPI        = "api"
	FactHistory    = "history"
	FactCoverage   = "coverage"
	FactCoChange   = "cochange"
	FactKnowledge  = "knowledge"
)

// factOrder is the order facts are shown in: what breaks the structure
// first, what callers feel next, what was left behind last.
var factOrder = map[string]int{FactCycle: 0, FactSignature: 1, FactHistory: 2, FactDependency: 3, FactLibrary: 4, FactClone: 5, FactAPI: 6, FactCoverage: 7, FactCoChange: 8, FactKnowledge: 9}

// graphs holds the dependency graph of the project after the change and
// the graph as it was before it, both keyed by repository-relative path.
type graphs struct {
	root       string
	head, base graph
	// workspace lists the packages the repository defines itself: importing
	// one is not using a library.
	workspace map[string]bool
}

// graph is a dependency graph of the production code, test files left out:
// a cycle through a test, or a test's first import, says nothing about the
// structure.
type graph struct {
	efferent  map[string][]string
	afferent  map[string][]string
	libraries map[string][]string
	// libraryUsers counts the files importing each module.
	libraryUsers map[string]int
	standard     map[string]struct{}
	// modules are the directories that hold a production file; a directory
	// of tests alone is not a module.
	modules map[string]bool
}

// source gives the text of a file of the graph by its repository path, or
// nil when the graph is built without texts (then every edge is kept).
func toGraph(root string, g analyzer.FileDependencyGraph, files []*pb.File, source func(rel string) string, idents writtenNames) graph {
	out := graph{efferent: map[string][]string{}, afferent: map[string][]string{}, libraries: map[string][]string{}, libraryUsers: map[string]int{}, standard: g.StandardLibraries, modules: map[string]bool{}}
	byRel := map[string]*pb.File{}
	for _, f := range files {
		if f == nil {
			continue
		}
		rel := relPath(root, f.Path)
		byRel[rel] = f
		if !IsTestPath(rel) {
			out.modules[module(rel)] = true
		}
	}
	names := namesInSource(source, byRel, idents)
	for from, tos := range g.Efferent {
		rel := relPath(root, from)
		if IsTestPath(rel) {
			continue
		}
		for _, to := range tos {
			toRel := relPath(root, to)
			if IsTestPath(toRel) || declarationEdge(rel, toRel) || !names(rel, toRel) {
				continue
			}
			out.efferent[rel] = append(out.efferent[rel], toRel)
			out.afferent[toRel] = append(out.afferent[toRel], rel)
		}
		sort.Strings(out.efferent[rel])
	}
	for from, libs := range g.Libraries {
		if rel := relPath(root, from); !IsTestPath(rel) {
			out.libraries[rel] = libs
		}
	}
	for lib, users := range g.LibraryUsers {
		out.libraryUsers[lib] = len(users)
	}
	return out
}

// namesInSource tells whether a file names a type the other declares. In
// C#, a `using Namespace;` directive is resolved to every file of the
// namespace, which is what the directive says and forty times what the file
// reads: the graph of the facts keeps, of those edges, the ones to a file
// whose class or interface the source names. Other languages import by
// file, package or class and keep every edge. Without sources, every edge
// is kept.
func namesInSource(source func(rel string) string, byRel map[string]*pb.File, idents writtenNames) func(from, to string) bool {
	if source == nil {
		return func(string, string) bool { return true }
	}
	if idents == nil {
		idents = writtenNames{}
	}
	declared := map[string][]string{}
	return func(from, to string) bool {
		if path.Ext(from) != ".cs" || path.Ext(to) != ".cs" {
			return true
		}
		ids, ok := idents[from]
		if !ok {
			ids = identifierSet(source(from))
			idents[from] = ids
		}
		names, ok := declared[to]
		if !ok {
			names = declaredTypes(byRel[to])
			declared[to] = names
		}
		for _, n := range names {
			if ids[n] {
				return true
			}
		}
		return false
	}
}

// writtenNames keeps the identifiers a file writes, by repository path.
// Reading and cutting up every source of a large repository is seconds of
// work: the graph before the change takes over what the graph after it
// found for the files the change leaves alone.
type writtenNames map[string]map[string]bool

// namesWrittenIn reads the C# files of a graph that depend on another, on
// every processor: they are the ones namesInSource asks about.
func namesWrittenIn(root string, g analyzer.FileDependencyGraph) writtenNames {
	var sources []string
	for from := range g.Efferent {
		if rel := relPath(root, from); path.Ext(rel) == ".cs" && !IsTestPath(rel) {
			sources = append(sources, rel)
		}
	}
	sets := make([]map[string]bool, len(sources))
	jobs := make(chan int, 64)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				text, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(sources[i])))
				sets[i] = identifierSet(string(text))
			}
		}()
	}
	for i := range sources {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	names := make(writtenNames, len(sources))
	for i, rel := range sources {
		names[rel] = sets[i]
	}
	return names
}

// without is the sets of every file but the given ones.
func (sets writtenNames) without(changed map[string]bool) writtenNames {
	kept := make(writtenNames, len(sets))
	for rel, set := range sets {
		if !changed[rel] {
			kept[rel] = set
		}
	}
	return kept
}

// declaredTypes lists the short names of the classes and interfaces a file declares.
func declaredTypes(f *pb.File) []string {
	if f == nil {
		return nil
	}
	var names []string
	for _, c := range engine.GetClassesInFile(f) {
		if c.Name != nil && c.Name.Short != "" {
			names = append(names, c.Name.Short)
		}
	}
	for _, i := range engine.GetInterfacesInFile(f) {
		if i.Name != nil && i.Name.Short != "" {
			names = append(names, i.Name.Short)
		}
	}
	return names
}

// sourceReader gives the text of a file of a graph: the snapshot's text when
// the file was parsed from memory, the working tree's otherwise.
func sourceReader(root string, snapshot *Parsed) func(rel string) string {
	cache := map[string]string{}
	return func(rel string) string {
		if text, ok := cache[rel]; ok {
			return text
		}
		var text string
		if snapshot != nil {
			if b, ok := snapshot.Source[rel]; ok {
				text = string(b)
			}
		}
		if text == "" {
			b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			text = string(b)
		}
		cache[rel] = text
		return text
	}
}

// declarationEdge tells, in Rust, the edge from a module file to a file it
// declares with `mod name;`: lib.rs, main.rs and mod.rs own their directory,
// name.rs owns the directory name/. Such an edge says which files make up
// the crate, not that the parent reads the child, and with the child's
// `use crate::` or `use super::` it would close a cycle in every crate, by
// construction. The graph of the facts leaves it out.
func declarationEdge(from, to string) bool {
	if path.Ext(from) != ".rs" || path.Ext(to) != ".rs" {
		return false
	}
	owned := path.Dir(from)
	switch path.Base(from) {
	case "lib.rs", "main.rs", "mod.rs":
	default:
		owned = strings.TrimSuffix(from, ".rs")
	}
	return path.Dir(to) == owned || (path.Base(to) == "mod.rs" && path.Dir(path.Dir(to)) == owned)
}

// buildGraphs takes the dependencies of the project after the change and
// resolves them as they were before it: the base version of every changed
// file stands in for its head version, under its head path so that imports
// resolve the same way, the deleted files come back and the new ones go.
func buildGraphs(root string, headGraph analyzer.FileDependencyGraph, head, base *Parsed, codeChanges, deletedCode []Change) graphs {
	changed := map[string]bool{}
	for _, c := range codeChanges {
		changed[c.Path] = true
	}
	var baseFiles []*pb.File
	for _, f := range head.All {
		if f == nil || changed[relPath(root, f.Path)] {
			continue
		}
		baseFiles = append(baseFiles, f)
	}
	stand := func(c Change) {
		if base == nil {
			return
		}
		if f := base.Files[c.Path]; f != nil {
			clone := proto.Clone(f).(*pb.File)
			clone.Path = filepath.Join(root, filepath.FromSlash(c.Path))
			baseFiles = append(baseFiles, clone)
		}
	}
	for _, c := range codeChanges {
		if c.Status != 'A' {
			stand(c)
		}
	}
	for _, c := range deletedCode {
		stand(c)
	}
	// The dependencies before the change are resolved while the graph after
	// it is put together: both only read the parsed files.
	resolved := make(chan analyzer.FileDependencyGraph, 1)
	go func() { resolved <- analyzer.FileDependencies(baseFiles) }()
	idents := namesWrittenIn(root, headGraph)
	headSide := toGraph(root, headGraph, head.All, sourceReader(root, nil), idents)
	for _, c := range deletedCode {
		changed[c.Path] = true
	}
	baseSide := toGraph(root, <-resolved, baseFiles, sourceReader(root, base), idents.without(changed))
	return graphs{root: root, head: headSide, base: baseSide, workspace: workspacePackages(root)}
}

// module is the unit dependencies are judged between: the directory of a
// file. A package in Go, a namespace folder elsewhere.
func module(rel string) string { return path.Dir(rel) }

// pathBetween finds a dependency path from one file to another in the
// graph, breadth first, and returns it with both ends; nil when there is
// none. Steps are bounded so that a huge graph does not stall the plan.
func (g graph) pathBetween(from, to string, maxSteps int) []string {
	if from == to {
		return []string{from}
	}
	parent := map[string]string{from: ""}
	queue := []string{from}
	for steps := 0; len(queue) > 0 && steps < maxSteps; steps++ {
		var next []string
		for _, u := range queue {
			for _, v := range g.efferent[u] {
				if _, seen := parent[v]; seen {
					continue
				}
				parent[v] = u
				if v == to {
					var chain []string
					for n := to; n != ""; n = parent[n] {
						chain = append([]string{n}, chain...)
					}
					return chain
				}
				next = append(next, v)
			}
		}
		queue = next
	}
	return nil
}

// moduleEdges lists the dependencies between modules, each once.
func (g graph) moduleEdges() map[[2]string]bool {
	edges := map[[2]string]bool{}
	for from, tos := range g.efferent {
		for _, to := range tos {
			if module(from) != module(to) {
				edges[[2]string{module(from), module(to)}] = true
			}
		}
	}
	return edges
}

// graphFacts compares the dependencies of the changed files before and
// after the change: a cycle that did not exist, a module that depends on
// another for the first time, a library nobody used. One fact of each kind
// per file at most.
func graphFacts(gs graphs, codeChanges []Change) []Fact {
	var facts []Fact
	baseModules := gs.base.moduleEdges()
	// A cycle is one fact, however many of its files the change touches,
	// and a change states at most three, the shortest: in the languages
	// where a cycle compiles, a wide refactoring closes dozens.
	seenCycle := map[string]bool{}
	var cycles, dependencies []Fact
	for _, c := range codeChanges {
		before := map[string]bool{}
		for _, to := range gs.base.efferent[c.Path] {
			before[to] = true
		}
		var cycle []string
		var newModules []string
		seenModule := map[string]bool{}
		for _, to := range gs.head.efferent[c.Path] {
			if before[to] || to == c.Path {
				continue
			}
			if back := gs.head.pathBetween(to, c.Path, maxCycleSteps); back != nil {
				if !throughBarrel(c.Path, back) && (cycle == nil || len(back) < len(cycle)) {
					cycle = back
				}
				continue
			}
			pair := [2]string{module(c.Path), module(to)}
			// A new directory depends on everything for the first time;
			// only a directory that existed is compared with its past.
			if pair[0] != pair[1] && !baseModules[pair] && !seenModule[pair[1]] && gs.base.modules[pair[0]] {
				seenModule[pair[1]] = true
				newModules = append(newModules, pair[1])
			}
		}
		if cycle != nil {
			chain := append([]string{c.Path}, cycle...)
			members := append([]string{}, chain[:len(chain)-1]...)
			sort.Strings(members)
			if key := strings.Join(members, "\x00"); !seenCycle[key] {
				seenCycle[key] = true
				cycles = append(cycles, newFact(FactCycle, c.Path, cycle,
					fmt.Sprintf("introduces a cycle: %s", strings.Join(codeAll(shortChain(chain)), " → "))))
			}
		}
		if len(newModules) > 0 {
			dependencies = append(dependencies, Fact{Kind: FactDependency, Path: c.Path, Files: newModules})
		}
		beforeLibs := map[string]bool{}
		for _, lib := range gs.base.libraries[c.Path] {
			beforeLibs[lib] = true
		}
		var newLibs []string
		seenLib := map[string]bool{}
		for _, lib := range gs.head.libraries[c.Path] {
			if beforeLibs[lib] || gs.base.libraryUsers[lib] > 0 {
				continue
			}
			if _, standard := gs.head.standard[lib]; standard || looksLikePath(gs.root, c.Path, lib) {
				continue
			}
			pkg := packageOf(c.Path, lib)
			if gs.inWorkspace(lib) || gs.inWorkspace(pkg) {
				continue
			}
			if !seenLib[pkg] {
				seenLib[pkg] = true
				newLibs = append(newLibs, pkg)
			}
		}
		if len(newLibs) > 0 {
			facts = append(facts, newFact(FactLibrary, c.Path, newLibs,
				fmt.Sprintf("first use of %s in the repository", joinWords(codeAll(newLibs), 3))))
		}
	}
	sort.SliceStable(cycles, func(i, j int) bool { return len(cycles[i].Files) < len(cycles[j].Files) })
	if len(cycles) > maxCycleFacts {
		cycles = cycles[:maxCycleFacts]
	}
	return append(append(cycles, dependencyFacts(dependencies)...), facts...)
}

// dependencyFacts words the first dependencies of a change, one fact per
// module that gained some, whatever the number of its files that did: a
// module that several modules start to depend on at once is told the other
// way round, once, since it is the same event seen from every user.
func dependencyFacts(perFile []Fact) []Fact {
	type gained struct {
		path    string
		targets []string
		seen    map[string]bool
	}
	byModule := map[string]*gained{}
	var order []string
	for _, f := range perFile {
		m := module(f.Path)
		g := byModule[m]
		if g == nil {
			g = &gained{path: f.Path, seen: map[string]bool{}}
			byModule[m] = g
			order = append(order, m)
		}
		for _, to := range f.Files {
			if !g.seen[to] {
				g.seen[to] = true
				g.targets = append(g.targets, to)
			}
		}
	}
	users := map[string][]string{}
	for _, m := range order {
		for _, to := range byModule[m].targets {
			users[to] = append(users[to], m)
		}
	}
	var facts []Fact
	told := map[string]bool{}
	for _, m := range order {
		g := byModule[m]
		var targets []string
		for _, to := range g.targets {
			if len(users[to]) >= 3 {
				if !told[to] {
					told[to] = true
					facts = append(facts, newFact(FactDependency, g.path, users[to],
						fmt.Sprintf("%s is depended on by %s for the first time", code(to), joinWords(codeAll(users[to]), 3))))
				}
				continue
			}
			targets = append(targets, to)
		}
		if len(targets) > 0 {
			facts = append(facts, newFact(FactDependency, g.path, targets,
				fmt.Sprintf("%s depends on %s for the first time", code(m), joinWords(codeAll(targets), 3))))
		}
	}
	return facts
}

// maxCycleFacts bounds the cycles stated for one change.
const maxCycleFacts = 3

// maxCycleSteps bounds the length of a cycle worth stating: a new edge
// that closes a loop through five files at most. A longer loop runs through
// constants, shared models and modules the change does not touch: true at
// the file level, but a reviewer cannot act on it, and in C# the edges of a
// namespace make such loops common. On the bench nearly every stated cycle
// stayed within that bound.
const maxCycleSteps = 4

// throughBarrel tells a cycle that goes through an index file in JavaScript
// and TypeScript, or a package __init__.py in Python: a barrel re-exporting
// its directory imports back what imports it by design, and the cycle says
// nothing.
func throughBarrel(from string, back []string) bool {
	var barrel func(string) bool
	switch path.Ext(from) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		barrel = func(p string) bool { return strings.HasPrefix(path.Base(p), "index.") }
	case ".py":
		barrel = func(p string) bool { return path.Base(p) == "__init__.py" }
	default:
		return false
	}
	for _, p := range append([]string{from}, back...) {
		if barrel(p) {
			return true
		}
	}
	return false
}

// workspacePackages lists the names of the packages the repository defines
// itself: the package.json names, the Cargo.toml package names, the module
// paths of nested go.mod files. Dependency directories and build outputs are
// not walked. Keys are made with packageKey.
func workspacePackages(root string) map[string]bool {
	names := map[string]bool{}
	skip := map[string]bool{"node_modules": true, "vendor": true, "target": true, "dist": true, "build": true, "out": true, "bower_components": true}
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if p != root && (skip[name] || strings.HasPrefix(name, ".")) || strings.Count(relPath(root, p), "/") > 6 {
				return filepath.SkipDir
			}
			return nil
		}
		switch d.Name() {
		case "package.json":
			if m := packageJSONName.FindSubmatch(readHead(p)); m != nil {
				names[packageKey(string(m[1]))] = true
			}
		case "Cargo.toml":
			if m := cargoPackageName.FindSubmatch(readHead(p)); m != nil {
				names[packageKey(string(m[1]))] = true
			}
		case "go.mod":
			if m := goModuleLine.FindSubmatch(readHead(p)); m != nil {
				names[packageKey(string(m[1]))] = true
			}
		}
		return nil
	})
	return names
}

var (
	packageJSONName  = regexp.MustCompile(`"name"\s*:\s*"([^"]+)"`)
	cargoPackageName = regexp.MustCompile(`(?s)\[package\][^\[]*?\bname\s*=\s*"([^"]+)"`)
	goModuleLine     = regexp.MustCompile(`(?m)^module\s+(\S+)`)
)

// inWorkspace tells an import of a package the repository defines: the
// package itself, a Rust crate's module, or a path under a Go module.
func (gs graphs) inWorkspace(lib string) bool {
	key := packageKey(lib)
	if gs.workspace[key] || gs.workspace[strings.SplitN(key, "::", 2)[0]] {
		return true
	}
	for name := range gs.workspace {
		if strings.Contains(name, "/") && strings.HasPrefix(key, name+"/") {
			return true
		}
	}
	return false
}

// readHead returns the first kilobytes of a file, enough for its manifest head.
func readHead(p string) []byte {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, 8192)
	n, _ := f.Read(buf)
	return buf[:n]
}

// packageKey compares package names the way import paths do: a Rust crate
// named with hyphens is imported with underscores, a Go module path is a
// prefix of its packages' paths.
func packageKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "-", "_"))
}

// isConfigFile tells the configuration files of the JavaScript tooling,
// whose exports are read by the tool, not called from the code.
func isConfigFile(rel string) bool {
	base := strings.ToLower(path.Base(rel))
	return strings.Contains(base, ".config.") || strings.HasSuffix(base, "rc.js") || strings.HasSuffix(base, "rc.cjs") || strings.HasSuffix(base, "rc.mjs") || strings.HasSuffix(base, "rc.ts")
}

// packageOf reduces a module to the package it belongs to, so that a
// package imported by two of its paths counts once: "@scope/name" or
// "name" in JavaScript and TypeScript, the first segment in Python, the
// module as it is elsewhere.
func packageOf(from, module string) string {
	switch path.Ext(from) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		parts := strings.Split(module, "/")
		if strings.HasPrefix(module, "@") && len(parts) >= 2 {
			return parts[0] + "/" + parts[1]
		}
		return parts[0]
	case ".py":
		return strings.SplitN(module, ".", 2)[0]
	}
	return module
}

// sourceExtensions are the files a bare JavaScript or TypeScript import
// may point to when the resolver could not tell.
var sourceExtensions = []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".d.ts", ".vue", ".svelte"}

// looksLikePath tells an import that names a directory of the repository
// (a path alias, "src/parser/type" in TypeScript, "python.pkg.mod" in
// Python, or a relative module) from a package of a registry: its first
// segment is a directory next to the importing file or above it. Java and
// C# namespaces are dotted too, but their first segment ("com", "System")
// is not a directory of the repository root, so they are left alone.
func looksLikePath(root, from, module string) bool {
	if strings.HasPrefix(module, ".") || strings.HasPrefix(module, "/") || strings.HasPrefix(module, "~") || strings.HasPrefix(module, "@/") || strings.HasPrefix(module, "#") {
		return true
	}
	// A file imported for its content (package.json, a stylesheet, an
	// image) is an asset of the repository, not a library.
	switch strings.ToLower(path.Ext(module)) {
	case ".json", ".css", ".scss", ".sass", ".less", ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".woff", ".woff2", ".ttf", ".txt", ".md", ".yaml", ".yml", ".toml", ".html", ".wasm", ".graphql", ".gql":
		return true
	}
	separator := "/"
	switch path.Ext(from) {
	case ".py":
		separator = "."
	case ".java", ".cs":
		return false
	}
	first := module
	if i := strings.Index(first, separator); i >= 0 {
		first = first[:i]
	}
	if first == "" || (separator == "/" && strings.Contains(first, ".")) {
		return false
	}
	script := false
	switch path.Ext(from) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		script = true
	}
	for dir := path.Dir(from); ; dir = path.Dir(dir) {
		candidate := filepath.Join(root, filepath.FromSlash(dir), first)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return true
		}
		if script {
			// "scan" next to the importing file is "./scan" that the
			// resolver did not bind, not a package.
			for _, ext := range sourceExtensions {
				if _, err := os.Stat(candidate + ext); err == nil {
					return true
				}
			}
		}
		if dir == "." || dir == "/" || dir == "" {
			return false
		}
	}
}

// joinWords lists words with commas and "and", the tail counted past max.
func joinWords(words []string, max int) string {
	if len(words) > max {
		return fmt.Sprintf("%s and %d more", strings.Join(words[:max], ", "), len(words)-max)
	}
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// shortChain shortens the paths of a cycle to their base names, keeping the
// directory when two names collide.
func shortChain(chain []string) []string {
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, p := range chain {
		if !seen[p] {
			seen[p] = true
			counts[path.Base(p)]++
		}
	}
	out := make([]string, 0, len(chain))
	for _, p := range chain {
		switch base := path.Base(p); {
		case counts[base] > 1:
			out = append(out, p)
		case genericName[base] && path.Dir(p) != ".":
			// mod.rs or index.ts says nothing on its own.
			out = append(out, path.Join(path.Base(path.Dir(p)), base))
		default:
			out = append(out, base)
		}
	}
	return out
}

// genericName lists the file names that only their directory tells apart.
var genericName = map[string]bool{"mod.rs": true, "lib.rs": true, "main.rs": true, "__init__.py": true, "index.ts": true, "index.tsx": true, "index.js": true, "index.jsx": true, "index.mjs": true, "main.go": true, "doc.go": true, "Program.cs": true}

// cloneFacts points at the twin of a touched function when the change does
// not touch it: half of the inconsistent changes to clones are faults
// (Juergens et al., 2009).
func cloneFacts(files []FileReport, changed map[string]bool) []Fact {
	var facts []Fact
	for _, f := range files {
		if f.Clone == nil || changed[f.Clone.Path] {
			continue
		}
		names := strings.SplitN(f.Clone.Function, " ~ ", 2)
		from, to := names[0], names[len(names)-1]
		facts = append(facts, newFact(FactClone, f.Path, []string{f.Clone.Path},
			fmt.Sprintf("%s is %d%% similar to %s, which this change does not touch", code(ShortName(from)+"()"), int(f.Clone.Similarity*100+0.5), code(f.Clone.Path+":"+ShortName(to)+"()"))))
	}
	return facts
}

var (
	exportKeyword = regexp.MustCompile(`(^|\s)(public|export|pub(\([^)]*\))?)\s`)
	hiddenKeyword = regexp.MustCompile(`\b(private|protected)\b`)
)

// isExported tells whether a function is part of what the rest of the code
// may call: by its name in Go and Python, by the keyword on its declaration
// line elsewhere. A free function in PHP or TypeScript without a keyword
// is exported in PHP and local in TypeScript.
func isExported(language, name, declaration string) bool {
	short := ShortName(name)
	switch language {
	case "Golang":
		r := []rune(short)
		return len(r) > 0 && unicode.IsUpper(r[0])
	case "Python":
		return !strings.HasPrefix(short, "_")
	case "PHP":
		if !strings.Contains(name, "::") {
			return true
		}
		return exportKeyword.MatchString(declaration) || !hiddenKeyword.MatchString(declaration)
	case "Ruby":
		// Methods are public unless the declaration says private or
		// protected, or the nearest governing visibility line does.
		return !hiddenKeyword.MatchString(declaration)
	}
	return exportKeyword.MatchString(declaration)
}

// declarationExpanders prepend language-specific context (visibility
// sections, attributes) that the declaration line alone does not carry.
var declarationExpanders = map[string]func(lines []string, start int, line string) string{
	"Ruby": expandRubyDeclaration,
}

// declarationOf is the text isExported reads. An expander may pull in a
// visibility section or attribute written beside the def.
func declarationOf(language string, lines []string, start int) string {
	line := sliceLines(lines, start, start)
	if expand, ok := declarationExpanders[language]; ok {
		return expand(lines, start, line)
	}
	return line
}

// nameIndex knows, for every identifier called somewhere in the project,
// the files that call it. It is built on demand and once.
type nameIndex struct {
	callers map[string]map[string]bool
}

func buildNameIndex(p *Parsed) *nameIndex {
	idx := &nameIndex{callers: map[string]map[string]bool{}}
	if p == nil {
		return idx
	}
	for rel, file := range p.Files {
		data, err := os.ReadFile(file.Path)
		if err != nil {
			continue
		}
		tokens := rawTokens(string(data))
		for i := 0; i+1 < len(tokens); i++ {
			if tokens[i+1] != "(" {
				continue
			}
			t := tokens[i]
			if t == "" || !(unicode.IsLetter(rune(t[0])) || t[0] == '_' || t[0] == '$') {
				continue
			}
			if idx.callers[t] == nil {
				idx.callers[t] = map[string]bool{}
			}
			idx.callers[t][rel] = true
		}
	}
	return idx
}

// callersOf lists the files calling a name, the file declaring it aside.
func (idx *nameIndex) callersOf(name, except string) []string {
	var out []string
	for rel := range idx.callers[ShortName(name)] {
		if rel != except {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

// signatureFacts reports the exported functions whose parameters changed,
// with the files that call them, and the exported functions the change
// adds that nothing calls yet. A caller is a file that holds the name
// followed by a parenthesis and depends on the file, or sits in its
// directory; when the graph knows no dependent, every file holding the
// name counts, and the fact says so.
func signatureFacts(gs graphs, head, base *Parsed, codeChanges []Change, names func() *nameIndex) []Fact {
	var facts []Fact
	for _, c := range codeChanges {
		var headFile, baseFile *pb.File
		if head != nil {
			headFile = head.Files[c.Path]
		}
		if base != nil {
			baseFile = base.Files[c.Path]
		}
		if headFile == nil {
			continue
		}
		language := languageOf(headFile, c.Path)
		source, err := os.ReadFile(headFile.Path)
		if err != nil {
			continue
		}
		lines := strings.Split(string(source), "\n")
		related := relatedFiles(gs.head, head, c.Path)
		callers := func(name string) ([]string, bool) {
			byName := names().callersOf(name, c.Path)
			if len(related) == 0 {
				return byName, false
			}
			var out []string
			for _, rel := range byName {
				if related[rel] {
					out = append(out, rel)
				}
			}
			return out, true
		}
		headFns, baseFns := review.CollectFunctions(headFile), review.CollectFunctions(baseFile)
		fnNames := make([]string, 0, len(headFns))
		for name := range headFns {
			fnNames = append(fnNames, name)
		}
		sort.Strings(fnNames)
		var unused []string
		for _, name := range fnNames {
			fn := headFns[name]
			if fn.Location == nil {
				continue
			}
			decl := declarationOf(language, lines, int(fn.Location.StartLine))
			if !isExported(language, name, decl) {
				continue
			}
			before, existed := baseFns[name]
			switch {
			case !existed:
				if isEntryPoint(name) || !touches(c.Hunks, int(fn.Location.StartLine), int(fn.Location.EndLine)) && c.Status != 'A' {
					continue
				}
				if len(names().callersOf(name, c.Path)) == 0 {
					unused = append(unused, code(ShortName(name)+"()"))
				}
			case !sameParameters(before, fn):
				files, resolved := callers(name)
				text := fmt.Sprintf("%s %s", code(ShortName(name)+"()"), parameterChange(before, fn))
				switch {
				case len(files) > 0 && resolved:
					text += fmt.Sprintf(", called from %d %s", len(files), Plural(len(files), "file"))
				case len(files) > 0:
					text += fmt.Sprintf(", called by name from %d %s", len(files), Plural(len(files), "file"))
				default:
					text += ", no caller in the repository"
				}
				facts = append(facts, newFact(FactSignature, c.Path, files, text))
			}
		}
		if len(unused) > 0 && !isConfigFile(c.Path) {
			shown := unused
			if len(shown) > 3 {
				shown = append(append([]string{}, shown[:3]...), fmt.Sprintf("+%d more", len(unused)-3))
			}
			facts = append(facts, newFact(FactAPI, c.Path, nil, fmt.Sprintf("%d new exported %s called nowhere yet: %s", len(unused), Plural(len(unused), "function"), strings.Join(shown, ", "))))
		}
	}
	return facts
}

// isEntryPoint names the functions a runtime calls, which no code needs to.
func isEntryPoint(name string) bool {
	short := strings.ToLower(ShortName(name))
	switch short {
	case "main", "init", "initialize", "__construct", "__destruct", "__invoke", "__tostring", "__get", "__set", "constructor", "new", "default", "drop", "fmt", "dispose", "finalize", "tostring", "equals", "hashcode", "gethashcode", "setup", "teardown", "run":
		return true
	}
	return strings.HasPrefix(short, "test")
}

// relatedFiles are the files that may call a file's functions: those the
// graph says depend on it, and those of its directory.
func relatedFiles(g graph, head *Parsed, rel string) map[string]bool {
	related := map[string]bool{}
	for _, dependent := range g.afferent[rel] {
		related[dependent] = true
	}
	if head != nil {
		dir := path.Dir(rel)
		for other := range head.Files {
			if other != rel && path.Dir(other) == dir {
				related[other] = true
			}
		}
	}
	return related
}

// sameParameters compares two parameter lists by count and, when the
// parser gives them, by type. Names are left out: renaming a parameter
// changes nothing for a caller.
func sameParameters(a, b *pb.StmtFunction) bool {
	if len(a.Parameters) != len(b.Parameters) {
		return false
	}
	for i := range a.Parameters {
		ta, tb := a.Parameters[i].GetType(), b.Parameters[i].GetType()
		if ta != "" && tb != "" && ta != tb {
			return false
		}
	}
	return true
}

// parameterChange words what happened to a parameter list: the counts, and
// the names that appeared or went when the lists tell them apart.
func parameterChange(before, after *pb.StmtFunction) string {
	text := fmt.Sprintf("went from %d to %d %s", len(before.Parameters), len(after.Parameters), Plural(len(after.Parameters), "parameter"))
	was := map[string]bool{}
	for _, p := range before.Parameters {
		was[p.GetName()] = true
	}
	is := map[string]bool{}
	for _, p := range after.Parameters {
		is[p.GetName()] = true
	}
	var added, dropped []string
	for _, p := range after.Parameters {
		if n := p.GetName(); n != "" && n != "_" && !was[n] {
			added = append(added, n)
		}
	}
	for _, p := range before.Parameters {
		if n := p.GetName(); n != "" && n != "_" && !is[n] {
			dropped = append(dropped, n)
		}
	}
	var notes []string
	if len(added) > 0 {
		notes = append(notes, "adds "+joinWords(codeAll(added), 3))
	}
	if len(dropped) > 0 {
		notes = append(notes, "drops "+joinWords(codeAll(dropped), 3))
	}
	if len(notes) == 0 && len(before.Parameters) == len(after.Parameters) {
		notes = append(notes, "types changed")
	}
	if len(notes) > 0 {
		text += " (" + strings.Join(notes, ", ") + ")"
	}
	return text
}

// sortFacts orders facts by kind, then by path.
func sortFacts(facts []Fact) {
	sort.SliceStable(facts, func(i, j int) bool {
		if factOrder[facts[i].Kind] != factOrder[facts[j].Kind] {
			return factOrder[facts[i].Kind] < factOrder[facts[j].Kind]
		}
		if facts[i].Path != facts[j].Path {
			return facts[i].Path < facts[j].Path
		}
		return facts[i].Text < facts[j].Text
	})
}

// collectFacts gathers every fact about a change and orders them. repo may
// be nil, in which case the history of functions is not asked.
func collectFacts(gs graphs, head, base *Parsed, codeChanges []Change, files []FileReport, repo *Repo, baseSha string, now int64, cov *Coverage) []Fact {
	changed := map[string]bool{}
	byPath := map[string]Change{}
	for _, c := range codeChanges {
		changed[c.Path] = true
		byPath[c.Path] = c
	}
	var names *nameIndex
	lazyNames := func() *nameIndex {
		if names == nil {
			names = buildNameIndex(head)
		}
		return names
	}
	facts := graphFacts(gs, codeChanges)
	facts = append(facts, cloneFacts(files, changed)...)
	facts = append(facts, signatureFacts(gs, head, base, codeChanges, lazyNames)...)
	facts = append(facts, historyFacts(repo, baseSha, base, files, byPath, now)...)
	facts = append(facts, coverageFacts(cov, files, byPath)...)
	sortFacts(facts)
	return facts
}

// FactsOf lists the facts about one file.
func FactsOf(facts []Fact, path string) []Fact {
	var out []Fact
	for _, f := range facts {
		if f.Path == path {
			out = append(out, f)
		}
	}
	return out
}
