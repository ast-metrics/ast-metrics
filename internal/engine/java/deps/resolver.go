package deps

import (
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/dependency"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"strings"
	"sync"
)

// Language is the value the Java engine writes in pb.File.ProgrammingLanguage.
const Language = "Java"

// FileDependencyResolver owns Java import resolution.
//
// A Java import names a type by its fully qualified name, so resolution is a
// lookup on that name and nothing else. Matching on the simple name instead,
// as the shared fallback does, cannot tell `com.demo.a.Item` from
// `com.demo.b.Item`: the very case the package system exists to disambiguate.
type FileDependencyResolver struct{}

var _ dependency.Resolver = (*FileDependencyResolver)(nil)

func NewFileDependencyResolver() *FileDependencyResolver {
	return &FileDependencyResolver{}
}

func (r *FileDependencyResolver) ForFiles(files []*pb.File) dependency.ScopedResolver {
	types := dependency.NewIndex()
	packages := dependency.NewIndex()

	for _, file := range files {
		path := file.GetPath()
		if file == nil || path == "" || file.GetProgrammingLanguage() != Language {
			continue
		}
		for _, namespace := range file.GetStmts().GetStmtNamespace() {
			if name := namespace.GetName(); name != nil {
				packages.Add(dependency.QualifiedOrShort(name), path)
			}
		}
		// Only the types declared at the top of a file answer to the name
		// of their package: `a.b.Inner` written in `a.b.Outer` is
		// `a.b.Outer.Inner`, and another file reaches it through Outer.
		type declared struct {
			name       string
			start, end int32
		}
		var found []declared
		for _, class := range engine.GetClassesInFile(file) {
			if name := class.GetName(); name != nil {
				found = append(found, declared{dependency.QualifiedOrShort(name), class.GetLocation().GetStartLine(), class.GetLocation().GetEndLine()})
			}
		}
		for _, itf := range engine.GetInterfacesInFile(file) {
			if name := itf.GetName(); name != nil {
				found = append(found, declared{dependency.QualifiedOrShort(name), itf.GetLocation().GetStartLine(), itf.GetLocation().GetEndLine()})
			}
		}
		for i, d := range found {
			nested := false
			for j, outer := range found {
				if i != j && outer.end > 0 && d.end > 0 && outer.start <= d.start && d.end <= outer.end && (outer.start < d.start || d.end < outer.end) {
					nested = true
					break
				}
			}
			if !nested {
				types.Add(d.name, path)
			}
		}
	}
	return &scopedFileDependencyResolver{types: types, packages: packages, own: map[*pb.File]*scope{}}
}

type scopedFileDependencyResolver struct {
	types    *dependency.Index
	packages *dependency.Index
	// own keeps, per file, what a name written without its package is read
	// against.
	lock sync.Mutex
	own  map[*pb.File]*scope
}

// scope is what a file sees without naming a package: the package it is
// in, and the types it imports by name.
type scope struct {
	pkg      string
	imported map[string]bool
}

func (r *scopedFileDependencyResolver) scopeOf(file *pb.File) *scope {
	r.lock.Lock()
	defer r.lock.Unlock()
	if known := r.own[file]; known != nil {
		return known
	}
	found := &scope{imported: map[string]bool{}}
	for _, namespace := range file.GetStmts().GetStmtNamespace() {
		if name := namespace.GetName(); name != nil {
			found.pkg = dependency.QualifiedOrShort(name)
			break
		}
	}
	for _, dep := range engine.DependenciesAtEveryScope(file) {
		if dep.GetNamespace() != "" && dep.GetClassName() != "" {
			found.imported[dep.GetClassName()] = true
		}
	}
	r.own[file] = found
	return found
}

var _ dependency.ScopedResolver = (*scopedFileDependencyResolver)(nil)
var _ dependency.StandardLibraryTeller = (*scopedFileDependencyResolver)(nil)

// IsStandardLibrary tells the packages of the platform from the ones of a
// dependency: java.*, javax.* and jdk.* ship with the runtime.
func (r *scopedFileDependencyResolver) IsStandardLibrary(pkg string) bool {
	for _, prefix := range [...]string{"java", "javax", "jdk"} {
		if pkg == prefix || strings.HasPrefix(pkg, prefix+".") {
			return true
		}
	}
	return false
}

func (r *scopedFileDependencyResolver) Resolve(source *pb.File, dep *pb.StmtExternalDependency) ([]string, bool) {
	if source == nil || dep == nil || source.GetProgrammingLanguage() != Language {
		return nil, false
	}

	// Every dependency of a Java file is claimed, resolved or not: the JDK and
	// the third-party jars are legitimately outside the analyzed scope, and an
	// unresolved `java.util.List` must not fall back to matching a project
	// class that happens to be called List.
	pkg, simpleName := dep.GetNamespace(), dep.GetClassName()

	// `import a.b.*;` carries no type name: it depends on the whole package.
	if simpleName == "" {
		return r.packages.Get(pkg), true
	}

	// A name written without a package and that no import brings in is a
	// type of the file's own package: Java needs no import for those, and
	// they are dependencies all the same.
	if pkg == "" {
		own := r.scopeOf(source)
		if own.imported[simpleName] {
			return nil, true
		}
		if own.pkg == "" {
			return r.types.Get(simpleName), true
		}
		return r.types.Get(own.pkg + "." + simpleName), true
	}

	if targets := r.types.Get(pkg + "." + simpleName); len(targets) > 0 {
		return targets, true
	}

	// The same lookup one level up covers the two forms that name something
	// inside a type rather than inside a package: a static import
	// (`import static a.b.C.m;` splits into "a.b.C" and "m") and a nested type
	// (`import a.b.Outer.Inner;`). Both are declared by the file that declares
	// the enclosing type.
	// A member of a nested type (`import static a.b.Outer.Inner.m;`) sits
	// further up still.
	for at := pkg; at != ""; {
		if targets := r.types.Get(at); len(targets) > 0 {
			return targets, true
		}
		cut := strings.LastIndex(at, ".")
		if cut < 0 {
			break
		}
		at = at[:cut]
	}
	return nil, true
}
