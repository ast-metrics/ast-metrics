package cribelo

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/csharp"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/ast-metrics/ast-metrics/internal/engine/java"
	"github.com/ast-metrics/ast-metrics/internal/engine/php"
	"github.com/ast-metrics/ast-metrics/internal/engine/python"
	"github.com/ast-metrics/ast-metrics/internal/engine/ruby"
	"github.com/ast-metrics/ast-metrics/internal/engine/rust"
	"github.com/ast-metrics/ast-metrics/internal/engine/typescript"
	filefinder "github.com/ast-metrics/ast-metrics/internal/file"
	"github.com/ast-metrics/ast-metrics/internal/review"
	pb "github.com/ast-metrics/ast-metrics/pb"
	log "github.com/sirupsen/logrus"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func newRunners() []engine.Engine {
	return []engine.Engine{
		&php.PhpRunner{}, &golang.GolangRunner{}, &python.PythonRunner{}, &rust.RustRunner{},
		&typescript.TypeScriptRunner{}, &java.JavaRunner{}, &csharp.CSharpRunner{},
		&ruby.RubyRunner{},
	}
}

// Parsed is a project parsed and analyzed, indexed by path relative to root.
type Parsed struct {
	Root  string
	Files map[string]*pb.File
	All   []*pb.File
	// Source holds the text of the files parsed from memory, a snapshot of
	// another revision; files parsed from the tree are read from disk.
	Source map[string][]byte
}

// analyzedExtensionList is the list form of analyzedExtensions.
func analyzedExtensionList() []string {
	exts := make([]string, 0, len(analyzedExtensions))
	for ext := range analyzedExtensions {
		exts = append(exts, ext)
	}
	sort.Strings(exts)
	return exts
}

// parseFiles parses and analyzes the given files (relative to root). Only
// those files are read: nothing is discovered by walking root, so ignored
// directories, build outputs and sample trees never slow the run down.
func parseFiles(root string, relPaths []string) (*Parsed, error) {
	log.SetLevel(log.ErrorLevel)
	config := configuration.NewConfiguration()
	if err := config.SetSourcesToAnalyzePath([]string{root}); err != nil {
		return nil, err
	}
	absolute := make([]string, 0, len(relPaths))
	for _, rel := range relPaths {
		if analyzedExtensions[strings.ToLower(filepath.Ext(rel))] {
			absolute = append(absolute, filepath.Join(root, filepath.FromSlash(rel)))
		}
	}
	sort.Strings(absolute)
	config.FileDiscovery = filefinder.NewFileDiscoveryFromFiles(absolute, analyzedExtensionList())
	files, err := engine.ParseFiles(config, newRunners())
	if err != nil {
		return nil, err
	}
	// Only the complexity is read from the analysis; the plan does not need the volume metrics.
	files = analyzer.AnalyzeFilesComplexity(files)
	for _, f := range files {
		slim(f)
	}
	// The files come back in the order of their paths, whatever the order
	// the engines ran in: the plan must not depend on it.
	sort.SliceStable(files, func(i, j int) bool {
		if files[i] == nil || files[j] == nil {
			return files[j] == nil && files[i] != nil
		}
		return files[i].Path < files[j].Path
	})
	parsed := &Parsed{Root: root, Files: make(map[string]*pb.File, len(files)), All: files}
	for _, f := range files {
		if f == nil {
			continue
		}
		parsed.Files[relPath(root, f.Path)] = f
	}
	return parsed, nil
}

// parseSnapshot materializes file contents under dir, keeping relative paths,
// and parses them: the engines read an old version without the tree being
// touched.
func parseSnapshot(dir string, contents map[string][]byte) (*Parsed, error) {
	rels := make([]string, 0, len(contents))
	for rel, data := range contents {
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return nil, err
		}
		rels = append(rels, rel)
	}
	parsed, err := parseFiles(dir, rels)
	if err != nil {
		return nil, err
	}
	parsed.Source = contents
	return parsed, nil
}

// slim drops from a parsed file what a plan never reads, and that is most
// of it. A parser writes down, for every function, its operators and its
// operands, which only the volume metrics count; and on every dependency,
// the name of the function it was found in, which is repeated on the
// hundreds of dependencies of a file. The same dependency is also written
// once per place it is named, when the graph only asks whether a scope
// names it: each scope keeps the first. On a C# repository of 18,000 files
// those made three quarters of the parsed tree: twelve gigabytes of memory
// to read the cache back, and as many bytes to read from the disk. Every
// file goes through it, read from the cache or not, so that the plan is the
// same either way.
func slim(file *pb.File) {
	if file == nil {
		return
	}
	slimMessage(file.ProtoReflect())
}

var (
	functionDescriptor   = (&pb.StmtFunction{}).ProtoReflect().Descriptor()
	dependencyDescriptor = (&pb.StmtExternalDependency{}).ProtoReflect().Descriptor()
	slimmedFields        = map[protoreflect.FullName][]protoreflect.FieldDescriptor{
		functionDescriptor.FullName():   {functionDescriptor.Fields().ByName("operators"), functionDescriptor.Fields().ByName("operands")},
		dependencyDescriptor.FullName(): {dependencyDescriptor.Fields().ByName("from")},
	}
)

// slimMessage walks a message and everything under it. The walk follows the
// schema, not a list of the statements known today: a kind of statement
// added to it tomorrow is walked as well.
func slimMessage(m protoreflect.Message) {
	for _, field := range slimmedFields[m.Descriptor().FullName()] {
		m.Clear(field)
	}
	if stmts, ok := m.Interface().(*pb.Stmts); ok && len(stmts.StmtExternalDependencies) > 1 {
		stmts.StmtExternalDependencies = namedOnce(stmts.StmtExternalDependencies)
	}
	m.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Kind() != protoreflect.MessageKind || field.IsMap() {
			return true
		}
		if field.IsList() {
			list := value.List()
			for i := 0; i < list.Len(); i++ {
				slimMessage(list.Get(i).Message())
			}
			return true
		}
		slimMessage(value.Message())
		return true
	})
}

// namedOnce keeps the first of the dependencies of a scope that name the
// same thing, in the order they were written.
func namedOnce(dependencies []*pb.StmtExternalDependency) []*pb.StmtExternalDependency {
	type name struct{ class, function, namespace string }
	seen := make(map[name]bool, len(dependencies))
	kept := dependencies[:0]
	for _, d := range dependencies {
		if d == nil {
			continue
		}
		key := name{d.GetClassName(), d.GetFunctionName(), d.GetNamespace()}
		if seen[key] {
			continue
		}
		seen[key] = true
		kept = append(kept, d)
	}
	clear(dependencies[len(kept):])
	return kept
}

func relPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

// afferentCounts returns, per relative path, how many files outside its own
// directory depend on it. Siblings are left out: they share a package or a
// module and lean on each other by construction, which says nothing about
// how far a change travels.
func afferentCounts(p *Parsed) map[string]int {
	if p == nil {
		return map[string]int{}
	}
	return afferentFromGraph(p, analyzer.FileDependencies(p.All))
}

// afferentFromGraph is afferentCounts on a graph already resolved.
func afferentFromGraph(p *Parsed, graph analyzer.FileDependencyGraph) map[string]int {
	counts := map[string]int{}
	for path, dependents := range graph.Afferent {
		rel := relPath(p.Root, path)
		n := 0
		for _, dependent := range dependents {
			if filepath.Dir(relPath(p.Root, dependent)) != filepath.Dir(rel) {
				n++
			}
		}
		counts[rel] = n
	}
	return counts
}

// buildCloneIndex fingerprints every function of the non-test files.
func buildCloneIndex(p *Parsed) *CloneIndex {
	idx := NewCloneIndex()
	if p == nil {
		return idx
	}
	// Files and functions are indexed in a fixed order so that two functions
	// equally similar to a candidate are always told apart the same way.
	rels := make([]string, 0, len(p.Files))
	for rel := range p.Files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		file := p.Files[rel]
		if file.GetIsTest() || IsTestPath(rel) || IsGeneratedPath(rel) {
			continue
		}
		data, err := os.ReadFile(file.Path)
		if err != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		functions := review.CollectFunctions(file)
		names := make([]string, 0, len(functions))
		for name := range functions {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fn := functions[name]
			if fn.Location == nil {
				continue
			}
			idx.Add(rel, name, int(fn.Location.StartLine), sliceLines(lines, int(fn.Location.StartLine), int(fn.Location.EndLine)))
		}
	}
	return idx
}
