package deps

import (
	"path/filepath"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/dependency"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// Language is the value the Ruby engine writes in pb.File.ProgrammingLanguage.
const Language = "Ruby"

// requireRelativeKind is the FunctionName the engine records for
// require_relative; a bare require uses "require".
const requireRelativeKind = "require_relative"

func isRequireRelative(dep *pb.StmtExternalDependency) bool {
	return dep != nil && dep.GetFunctionName() == requireRelativeKind
}

// FileDependencyResolver owns Ruby's two dependency shapes.
//
// require_relative names a file next to the requiring file. require names a
// feature on the load path: a standard library or a gem, not a file of the
// project. A constant names a class the way it is written.
type FileDependencyResolver struct{}

var _ dependency.Resolver = (*FileDependencyResolver)(nil)

func NewFileDependencyResolver() *FileDependencyResolver {
	return &FileDependencyResolver{}
}

func (r *FileDependencyResolver) ForFiles(files []*pb.File) dependency.ScopedResolver {
	resolver := &scopedFileDependencyResolver{
		paths:     map[string]string{},
		types:     dependency.NewIndex(),
		requires:  map[string]map[string]bool{},
		relatives: map[string]map[string]bool{},
	}
	for _, file := range files {
		if file == nil || file.GetProgrammingLanguage() != Language || file.GetPath() == "" {
			continue
		}
		path := file.GetPath()
		resolver.paths[filepath.Clean(path)] = path
		for _, class := range engine.GetClassesInFile(file) {
			if class == nil || class.Name == nil {
				continue
			}
			resolver.types.Add(class.Name.GetQualified(), path)
			resolver.types.Add(class.Name.GetShort(), path)
		}
		for _, dep := range engine.GetDependenciesInFile(file) {
			if dep == nil || dep.GetClassName() != "" || dep.GetNamespace() == "" {
				continue
			}
			if resolver.requires[path] == nil {
				resolver.requires[path] = map[string]bool{}
				resolver.relatives[path] = map[string]bool{}
			}
			resolver.requires[path][dep.GetNamespace()] = true
			// Only require_relative resolves beside the file; a dotted
			// require "./foo" still searches the load path.
			if isRequireRelative(dep) {
				resolver.relatives[path][dep.GetNamespace()] = true
			}
		}
	}
	return resolver
}

type scopedFileDependencyResolver struct {
	paths     map[string]string
	types     *dependency.Index
	requires  map[string]map[string]bool
	relatives map[string]map[string]bool
}

var (
	_ dependency.ScopedResolver        = (*scopedFileDependencyResolver)(nil)
	_ dependency.LibraryTeller         = (*scopedFileDependencyResolver)(nil)
	_ dependency.StandardLibraryTeller = (*scopedFileDependencyResolver)(nil)
)

func (r *scopedFileDependencyResolver) Resolve(source *pb.File, dep *pb.StmtExternalDependency) ([]string, bool) {
	if source == nil || dep == nil || source.GetProgrammingLanguage() != Language {
		return nil, false
	}
	if dep.GetClassName() == "" {
		return r.resolveRequire(source, dep), true
	}
	return r.resolveType(dep), true
}

func (r *scopedFileDependencyResolver) resolveRequire(source *pb.File, dep *pb.StmtExternalDependency) []string {
	spec := dep.GetNamespace()
	if spec == "" {
		return nil
	}
	if isRequireRelative(dep) {
		return r.relative(source.GetPath(), spec)
	}
	// The project is not on the load path, and a syntax-level engine cannot
	// see a program that adds it. A dotted require "./foo" is still a
	// load-path lookup, not require_relative.
	return nil
}

func (r *scopedFileDependencyResolver) relative(source, spec string) []string {
	dir := filepath.Dir(source)
	clean := filepath.Clean(filepath.Join(dir, filepath.FromSlash(spec)))
	candidates := []string{clean}
	if filepath.Ext(clean) == "" {
		candidates = append(candidates, clean+".rb")
	}
	var found []string
	seen := map[string]bool{}
	for _, candidate := range candidates {
		if path := r.paths[candidate]; path != "" && !seen[path] {
			seen[path] = true
			found = append(found, path)
		}
	}
	return found
}

func (r *scopedFileDependencyResolver) resolveType(dep *pb.StmtExternalDependency) []string {
	name := dep.GetClassName()
	if ns := dep.GetNamespace(); ns != "" {
		// A qualified constant names its namespace exactly. When the project
		// does not declare it, the constant is foreign (a gem's, e.g.
		// SomeGem::User) and must not fall back to a project type that merely
		// shares the leaf name.
		return r.types.Get(ns + "::" + name)
	}
	if from := dep.GetFrom(); from != "" {
		for scope := from; scope != ""; scope = parentScope(scope) {
			if targets := r.types.Get(scope + "::" + name); len(targets) > 0 {
				return targets
			}
		}
	}
	// A bare name resolves to the top-level constant only when the project
	// has exactly one; two Error classes would otherwise both become deps.
	return r.types.GetUnambiguous(name)
}

func parentScope(name string) string {
	if i := strings.LastIndex(name, "::"); i > 0 {
		return name[:i]
	}
	return ""
}

// IsLibrary reports a require that names a library; require_relative names a
// file, so a missing one is a broken import, not a library.
func (r *scopedFileDependencyResolver) IsLibrary(source *pb.File, module string) bool {
	if source == nil {
		return false
	}
	return r.requires[source.GetPath()][module] && !r.relatives[source.GetPath()][module]
}

// IsStandardLibrary reports features that ship with Ruby, including the
// default gems that are loaded by require without a Gemfile.
func (r *scopedFileDependencyResolver) IsStandardLibrary(module string) bool {
	return standardLibraries[module]
}

var standardLibraries = func() map[string]bool {
	names := map[string]bool{}
	for _, name := range strings.Fields(`
		abbrev base64 benchmark bigdecimal bundler cgi csv date delegate digest
		digest/md5 digest/sha1 digest/sha2 did_you_mean drb english erb etc
		fcntl fiddle fileutils find forwardable io/console
		io/nonblock io/wait ipaddr json logger minitest mkmf monitor mutex_m
		net/http net/https net/imap net/pop net/smtp net/ftp nkf observer
		open-uri open3 openssl optparse ostruct pathname pp prettyprint prism pstore
		psych racc rake rbconfig readline reline resolv ripper rubygems scanf
		securerandom set shellwords singleton socket stringio strscan syslog
		tempfile time timeout tmpdir tsort uri weakref yaml zlib
	`) {
		names[name] = true
	}
	return names
}()
