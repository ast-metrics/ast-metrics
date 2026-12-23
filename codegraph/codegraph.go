// Package codegraph is the engine seen from outside: the files of a tree, in
// every supported language, and the imports between them once resolved. It
// carries no metric and no opinion. Tools built on AST Metrics start here
// when the dependency graph is all they need.
package codegraph

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"

	"github.com/ast-metrics/ast-metrics/internal/engine/treesitter"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/cpp"
	"github.com/ast-metrics/ast-metrics/internal/engine/csharp"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	gomodule "github.com/ast-metrics/ast-metrics/internal/engine/golang/module"
	"github.com/ast-metrics/ast-metrics/internal/engine/java"
	"github.com/ast-metrics/ast-metrics/internal/engine/php"
	"github.com/ast-metrics/ast-metrics/internal/engine/python"
	"github.com/ast-metrics/ast-metrics/internal/engine/ruby"
	"github.com/ast-metrics/ast-metrics/internal/engine/rust"
	rustmodule "github.com/ast-metrics/ast-metrics/internal/engine/rust/module"
	"github.com/ast-metrics/ast-metrics/internal/engine/typescript"
	filefinder "github.com/ast-metrics/ast-metrics/internal/file"
	pb "github.com/ast-metrics/ast-metrics/pb"
	log "github.com/sirupsen/logrus"
	"google.golang.org/protobuf/proto"
)

// Extensions are the files the engines read.
var Extensions = []string{
	".cc", ".cpp", ".cs", ".cxx", ".go", ".h", ".hh", ".hpp", ".hxx",
	".java", ".php", ".py", ".rb", ".rs", ".ts", ".tsx",
}

var extensionSet = func() map[string]bool {
	set := map[string]bool{}
	for _, ext := range Extensions {
		set[ext] = true
	}
	return set
}()

// Analyzed tells whether the engines read a file of that name.
func Analyzed(rel string) bool { return extensionSet[strings.ToLower(path.Ext(rel))] }

// Needed tells whether reading a tree takes that file on disk: the sources
// the engines parse, and the manifests they look for around them. The rest
// of a repository (assets, data, documentation) can stay out of a tree that
// is laid out only to be read.
func Needed(rel string) bool {
	if Analyzed(rel) {
		return true
	}
	switch base := path.Base(rel); base {
	case "go.mod", "go.work", "Cargo.toml", "composer.json":
		return true
	default:
		return markers[base]
	}
}

// File is one parsed file. Path is relative to the root, with slashes.
type File struct {
	Path     string
	Language string
	Lines    int
	Test     bool
}

// Graph is a tree parsed and resolved. Every path is relative to the root.
type Graph struct {
	// Files are sorted by path.
	Files []File
	// Imports maps a file onto the files of the tree it imports, sorted.
	Imports map[string][]string
	// GoPackageImports records cases where refineGo retained a package
	// because it could not narrow the import to specific files. Keys are
	// importing file, then imported directory. Other edges are still static.
	GoPackageImports map[string]map[string]bool `json:",omitempty"`
	// Libraries maps a file onto the modules it imports that resolve to no
	// file of the tree, spelled the way the import spells them.
	Libraries map[string][]string
	// Standard holds the modules of Libraries that ship with a language.
	Standard map[string]bool
	// Parsed counts the files that had to be parsed; the others were read
	// from the cache.
	Parsed int
}

// Options tunes Parse.
type Options struct {
	// TestHelpers connects Go tests to helpers declared in other test files.
	TestHelpers bool
	// CacheDir keeps the parsed form of every file, keyed by its content,
	// its path and the manifests of the tree. Empty keeps nothing on disk.
	CacheDir string
	// Contents names the content of files by something cheaper to get than
	// the content itself, such as the id git gives a blob. A file named
	// there is read only when it has to be parsed.
	Contents map[string]string
}

// memo keeps, per root, the parsed files of the last tree read there: a
// tool that walks through the revisions of a tree parses and decodes only
// what changed from one to the next.
var (
	memoLock sync.Mutex
	memo     = map[string]map[string]*pb.File{}
)

// Parse reads the given files of root and resolves their imports against
// each other. tree lists every file of the tree, analyzed or not: manifests
// are found there, and they are part of what a file is parsed from.
func Parse(root string, tree []string, opts Options) (*Graph, error) {
	// What the engines say while reading a graph is noise to who asked for one,
	// but the level belongs to the program: it is given back.
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.ErrorLevel)
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var analyzed []string
	for _, rel := range tree {
		if Analyzed(rel) {
			analyzed = append(analyzed, rel)
		}
	}
	sort.Strings(analyzed)

	contexts := newContexts(root, tree)
	cacheDir := ""
	if id := BuildID(); opts.CacheDir != "" && id != "" {
		cacheDir = filepath.Join(opts.CacheDir, id)
	}

	type slot struct {
		rel, key string
		file     *pb.File
	}
	memoLock.Lock()
	known := memo[root]
	memoLock.Unlock()
	slots := make([]slot, len(analyzed))
	jobs := make(chan int, 64)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				s := &slots[i]
				abs := filepath.Join(root, filepath.FromSlash(s.rel))
				h := sha256.New()
				h.Write(contexts.of(path.Dir(s.rel)))
				fmt.Fprintf(h, "\x00%s\x00", s.rel)
				if id := opts.Contents[s.rel]; id != "" {
					fmt.Fprintf(h, "id\x00%s", id)
				} else {
					content, err := os.ReadFile(abs)
					if err != nil {
						continue
					}
					h.Write(content)
				}
				s.key = hex.EncodeToString(h.Sum(nil))[:40]
				if kept := known[s.rel+"\x00"+s.key]; kept != nil {
					s.file = kept
					continue
				}
				if cacheDir == "" {
					continue
				}
				data, err := os.ReadFile(filepath.Join(cacheDir, s.key[:2], s.key[2:]))
				if err != nil {
					continue
				}
				file := &pb.File{}
				if proto.Unmarshal(data, file) == nil {
					if !keepAll {
						slim(file)
					}
					file.Path = abs
					s.file = file
				}
			}
		}()
	}
	for i, rel := range analyzed {
		slots[i].rel = rel
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	var missing []string
	index := make(map[string]int, len(slots))
	for i, s := range slots {
		index[s.rel] = i
		if s.file == nil && s.key != "" {
			missing = append(missing, filepath.Join(root, filepath.FromSlash(s.rel)))
		}
	}
	if len(missing) > 0 {
		fresh, err := parse(root, missing)
		if err != nil {
			return nil, err
		}
		for _, file := range fresh {
			if file == nil {
				continue
			}
			i, ok := index[relative(root, file.Path)]
			if !ok {
				continue
			}
			if !keepAll {
				slim(file)
			}
			slots[i].file = file
			if cacheDir != "" {
				if data, err := proto.Marshal(file); err == nil {
					writeAtomic(filepath.Join(cacheDir, slots[i].key[:2], slots[i].key[2:]), data)
				}
			}
		}
	}

	latest := make(map[string]*pb.File, len(slots))
	for _, s := range slots {
		if s.file != nil {
			latest[s.rel+"\x00"+s.key] = s.file
		}
	}
	memoLock.Lock()
	memo[root] = latest
	memoLock.Unlock()

	files := make([]*pb.File, 0, len(slots))
	graph := &Graph{Imports: map[string][]string{}, Libraries: map[string][]string{}, Standard: map[string]bool{}, Parsed: len(missing)}
	for _, s := range slots {
		if s.file == nil {
			continue
		}
		files = append(files, s.file)
		graph.Files = append(graph.Files, File{
			Path:     s.rel,
			Language: s.file.GetProgrammingLanguage(),
			Lines:    int(s.file.GetLinesOfCode().GetLinesOfCode()),
			Test:     s.file.GetIsTest(),
		})
	}
	resolved := analyzer.AllFileDependencies(files)
	for from, targets := range resolved.Efferent {
		rels := make([]string, 0, len(targets))
		for _, to := range targets {
			rels = append(rels, relative(root, to))
		}
		sort.Strings(rels)
		graph.Imports[relative(root, from)] = rels
	}
	refineGo(root, graph, opts.TestHelpers)
	for from, modules := range resolved.Libraries {
		list := append([]string(nil), modules...)
		sort.Strings(list)
		graph.Libraries[relative(root, from)] = list
	}
	for module := range resolved.StandardLibraries {
		graph.Standard[module] = true
	}
	return graph, nil
}

// keepAll leaves the parsed files as they come, to check that the graph
// read from slimmed files is the same.
var keepAll bool

// slim makes a parsed file lighter to hold without changing anything that
// is read from it. Most of its weight is the same dependency written again
// at every level it sits under, the file, the namespace, the class and the
// function, each time with strings of its own: they become one string. A
// history holds several trees of parsed files at once, and this is what
// they weigh.
func slim(file *pb.File) {
	words := map[string]string{}
	word := func(s string) string {
		if kept, ok := words[s]; ok {
			return kept
		}
		words[s] = s
		return s
	}
	var inside func(stmts *pb.Stmts)
	inside = func(stmts *pb.Stmts) {
		if stmts == nil {
			return
		}
		for _, d := range stmts.StmtExternalDependencies {
			if d != nil {
				d.Namespace, d.ClassName, d.FunctionName, d.From = word(d.Namespace), word(d.ClassName), word(d.FunctionName), word(d.From)
			}
		}
		for _, s := range stmts.StmtClass {
			inside(s.Stmts)
		}
		for _, s := range stmts.StmtFunction {
			inside(s.Stmts)
		}
		for _, s := range stmts.StmtInterface {
			inside(s.Stmts)
		}
		for _, s := range stmts.StmtTrait {
			inside(s.Stmts)
		}
		for _, s := range stmts.StmtNamespace {
			inside(s.Stmts)
		}
		for _, s := range stmts.StmtUse {
			inside(s.Stmts)
		}
	}
	inside(file.GetStmts())
}

// withMetrics makes parse compute everything, to check that the graph
// read from the structure alone is the same.
var withMetrics bool

// structure serialises the parses that read the structure only.
var structure sync.Mutex

func parse(root string, absolute []string) ([]*pb.File, error) {
	config := configuration.NewConfiguration()
	if err := config.SetSourcesToAnalyzePath([]string{root}); err != nil {
		return nil, err
	}
	sort.Strings(absolute)
	config.FileDiscovery = filefinder.NewFileDiscoveryFromFiles(absolute, Extensions)
	// A graph is read from the structure of the code, not from its metrics.
	structure.Lock()
	defer structure.Unlock()
	defer treesitter.StructureOnly.Store(treesitter.StructureOnly.Swap(!withMetrics))
	return engine.ParseFiles(config, []engine.Engine{
		&php.PhpRunner{}, &golang.GolangRunner{}, &python.PythonRunner{}, &rust.RustRunner{},
		&typescript.TypeScriptRunner{}, &java.JavaRunner{}, &csharp.CSharpRunner{}, &cpp.CppRunner{},
		&ruby.RubyRunner{},
	})
}

func relative(root, abs string) string {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}

// contexts tells what a file is parsed from besides its own content: the
// engines name a file after the package it sits in, and read that from the
// directories above it. Only what they read is kept, so that bumping a
// dependency in a manifest does not make every file new:
//
//   - Go: the module path of the go.mod files above;
//   - Rust: the package name of the Cargo.toml files above;
//   - TypeScript: where the package.json, tsconfig.json and jsconfig.json are;
//   - Python: where the __init__.py and the project manifests are.
type contexts struct {
	// marks holds, per directory, what it says to the files below it.
	marks map[string]string
	lock  sync.Mutex
	known map[string][]byte
}

var markers = map[string]bool{
	"package.json": true, "tsconfig.json": true, "jsconfig.json": true,
	"__init__.py": true, "pyproject.toml": true, "setup.py": true, "setup.cfg": true,
}

func newContexts(root string, tree []string) *contexts {
	c := &contexts{marks: map[string]string{}, known: map[string][]byte{}}
	sorted := append([]string(nil), tree...)
	sort.Strings(sorted)
	for _, rel := range sorted {
		dir, base := path.Dir(rel), path.Base(rel)
		switch {
		case markers[base]:
			c.marks[dir] += base + "\x00"
		case base == "go.mod":
			content, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			c.marks[dir] += "go.mod=" + gomodule.PathIn(string(content)) + "\x00"
		case base == "Cargo.toml":
			content, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			c.marks[dir] += "Cargo.toml=" + rustmodule.PackageNameIn(string(content)) + "\x00"
		}
	}
	return c
}

// of digests what the directories above dir, dir included, say.
func (c *contexts) of(dir string) []byte {
	c.lock.Lock()
	defer c.lock.Unlock()
	return c.digest(dir)
}

func (c *contexts) digest(dir string) []byte {
	if sum, ok := c.known[dir]; ok {
		return sum
	}
	h := sha256.New()
	if dir != "." && dir != "" {
		h.Write(c.digest(path.Dir(dir)))
	}
	fmt.Fprintf(h, "\x00%s\x00%s", path.Base(dir), c.marks[dir])
	sum := h.Sum(nil)
	c.known[dir] = sum
	return sum
}

var (
	buildOnce sync.Once
	buildKey  string
)

// BuildID names the build of the engine, short enough to be part of a path:
// whatever is kept on disk of what an engine read has to be kept under it.
// Empty when the build cannot be told, and then nothing should be kept.
func BuildID() string {
	identity := buildIdentity()
	if identity == "" {
		return ""
	}
	id := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(id[:6])
}

// buildIdentity tells one build of the engine from another: a parser that
// changed must not read what the previous one wrote.
func buildIdentity() string {
	buildOnce.Do(func() {
		const module = "github.com/ast-metrics/ast-metrics"
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, m := range append([]*debug.Module{&info.Main}, info.Deps...) {
				if m.Path != module {
					continue
				}
				if m.Replace != nil {
					break
				}
				if v := m.Version; v != "" && v != "(devel)" && !strings.Contains(v, "+dirty") {
					buildKey = v
					return
				}
			}
		}
		if exe, err := os.Executable(); err == nil {
			if stat, err := os.Stat(exe); err == nil {
				buildKey = fmt.Sprintf("local-%d-%d", stat.Size(), stat.ModTime().UnixNano())
			}
		}
	})
	return buildKey
}

func writeAtomic(target string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), "tmp-")
	if err != nil {
		return
	}
	_, err = tmp.Write(data)
	tmp.Close()
	if err != nil || os.Rename(tmp.Name(), target) != nil {
		os.Remove(tmp.Name())
	}
}
