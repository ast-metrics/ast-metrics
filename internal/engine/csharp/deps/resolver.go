package deps

import (
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/dependency"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"strings"
	"sync"
)

// Language is the value the C# engine writes in pb.File.ProgrammingLanguage.
const Language = "C#"

// FileDependencyResolver owns C# using resolution.
//
// C# is the one language of the set where a name says nothing about a file: a
// namespace is declared by as many files as its author likes, in any
// directory, and a `using` names a namespace, not a type. What a file
// depends on is therefore read from the types it names: each is looked up
// the way the compiler does, in the namespace of the file, in the ones that
// enclose it, and in the ones it uses. `using static` and alias forms name a
// type and resolve to the file that declares it.
//
// A `using` whose namespace gives the file none of the types it names still
// counts, for all of the namespace: extension methods are called without
// naming the class that holds them, and nothing in the tree tells them from
// a using that is not needed. There, an edge too many is preferred to one
// too few.
type FileDependencyResolver struct{}

var _ dependency.Resolver = (*FileDependencyResolver)(nil)

func NewFileDependencyResolver() *FileDependencyResolver {
	return &FileDependencyResolver{}
}

func (r *FileDependencyResolver) ForFiles(files []*pb.File) dependency.ScopedResolver {
	namespaces := dependency.NewIndex()
	types := dependency.NewIndex()
	namespaceEnds, typeEnds := map[string]struct{}{}, map[string]struct{}{}

	for _, file := range files {
		path := file.GetPath()
		if file == nil || path == "" || file.GetProgrammingLanguage() != Language {
			continue
		}
		for _, namespace := range file.GetStmts().GetStmtNamespace() {
			if name := namespace.GetName(); name != nil {
				namespaces.Add(dependency.QualifiedOrShort(name), path)
				namespaceEnds[lastSegment(dependency.QualifiedOrShort(name))] = struct{}{}
			}
		}
		// Only the types declared at the top of a file answer to the name
		// of their namespace: a type nested in another is reached through
		// it.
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
				typeEnds[lastSegment(d.name)] = struct{}{}
			}
		}
	}
	return &scopedFileDependencyResolver{namespaces: namespaces, types: types, namespaceEnds: namespaceEnds, typeEnds: typeEnds, own: map[*pb.File]*scope{}}
}

// lastSegment is what follows the last dot of a dotted name, the name
// itself when it has none.
func lastSegment(dotted string) string {
	return dotted[strings.LastIndex(dotted, ".")+1:]
}

type scopedFileDependencyResolver struct {
	namespaces *dependency.Index
	types      *dependency.Index
	// namespaceEnds and typeEnds hold the last segment of every namespace
	// and of every type of the project. Most of the names a file writes
	// are no type of the project (string, List, Task): a name whose last
	// segment ends no declared type is found under no namespace, and is
	// not looked up under each namespace in sight.
	namespaceEnds map[string]struct{}
	typeEnds      map[string]struct{}
	// own keeps, per file, where the names it writes are looked up.
	lock sync.Mutex
	own  map[*pb.File]*scope
}

// mayBeType tells whether some type of the project ends in the last segment
// of a name: when none does, no prefix makes the name a type.
func (r *scopedFileDependencyResolver) mayBeType(name string) bool {
	_, found := r.typeEnds[lastSegment(name)]
	return found
}

// mayBeNamed is mayBeType for a name that may be an attribute written
// without the end of its name.
func (r *scopedFileDependencyResolver) mayBeNamed(name string) bool {
	if r.mayBeType(name) {
		return true
	}
	_, found := r.typeEnds[lastSegment(name)+"Attribute"]
	return found
}

// mayBeNamespace tells whether some namespace of the project ends in the
// last segment of a name.
func (r *scopedFileDependencyResolver) mayBeNamespace(name string) bool {
	_, found := r.namespaceEnds[lastSegment(name)]
	return found
}

// scope is where a file looks a name up: the namespaces it is in, those
// that enclose them, and those it uses. given tells the namespaces that
// gave the file at least one of the types it names, with the files that
// declare those.
type scope struct {
	visible []string
	given   map[string][]string
}

func (r *scopedFileDependencyResolver) scopeOf(file *pb.File) *scope {
	r.lock.Lock()
	defer r.lock.Unlock()
	if known := r.own[file]; known != nil {
		return known
	}
	found := &scope{given: map[string][]string{}}
	seen := map[string]bool{}
	see := func(namespace string) {
		if namespace != "" && !seen[namespace] {
			seen[namespace] = true
			found.visible = append(found.visible, namespace)
		}
	}
	for _, namespace := range file.GetStmts().GetStmtNamespace() {
		if name := namespace.GetName(); name != nil {
			for at := dependency.QualifiedOrShort(name); at != ""; {
				see(at)
				cut := strings.LastIndex(at, ".")
				if cut < 0 {
					break
				}
				at = at[:cut]
			}
		}
	}
	deps := engine.DependenciesAtEveryScope(file)
	enclosing := append([]string(nil), found.visible...)
	for _, dep := range deps {
		if dep.GetNamespace() == "" || dep.GetClassName() != "" {
			continue
		}
		used := dep.GetNamespace()
		// `using Models;` written inside `namespace Shop` is Shop.Models
		// when there is one.
		if !r.namespaces.Has(used) && r.mayBeNamespace(used) {
			for _, namespace := range enclosing {
				if r.namespaces.Has(namespace + "." + used) {
					used = namespace + "." + used
					break
				}
			}
		}
		see(used)
	}
	r.own[file] = found
	for _, dep := range deps {
		if dep.GetNamespace() != "" {
			if targets, namespace := r.typed(found, dep.GetNamespace()); namespace != "" {
				found.given[namespace] = append(found.given[namespace], targets...)
			}
		}
	}
	for _, dep := range deps {
		if dep.GetNamespace() == "" && dep.GetClassName() != "" && r.mayBeNamed(dep.GetClassName()) {
			for _, namespace := range found.visible {
				if targets := r.named(namespace, dep.GetClassName()); len(targets) > 0 {
					found.given[namespace] = append(found.given[namespace], targets...)
					break
				}
			}
		}
	}
	return found
}

// typed returns the files that declare the type a dotted name ends in, and
// the namespace in sight it was found from, empty when the name is whole.
// The name is read as it is, then from each namespace in sight; a type
// nested in another (Outer.Inner) is declared by the file of the outer one.
func (r *scopedFileDependencyResolver) typed(own *scope, dotted string) ([]string, string) {
	for at := dotted; at != ""; {
		// Shortened, the name of a namespace can end on a type that bears
		// the name of its first segment: Tetris.Models is no type nested
		// in the class Tetris of the namespace Tetris.
		if at != dotted && r.isNamespace(own, dotted) {
			break
		}
		if r.mayBeType(at) {
			if targets := r.types.Get(at); len(targets) > 0 {
				return targets, ""
			}
			for _, namespace := range own.visible {
				if targets := r.types.Get(namespace + "." + at); len(targets) > 0 {
					return targets, namespace
				}
			}
		}
		cut := strings.LastIndex(at, ".")
		if cut < 0 {
			break
		}
		at = at[:cut]
	}
	return nil, ""
}

// isNamespace tells whether a dotted name is a namespace of the project,
// read as it is or from a namespace in sight.
func (r *scopedFileDependencyResolver) isNamespace(own *scope, dotted string) bool {
	if !r.mayBeNamespace(dotted) {
		return false
	}
	if r.namespaces.Has(dotted) {
		return true
	}
	for _, namespace := range own.visible {
		if r.namespaces.Has(namespace + "." + dotted) {
			return true
		}
	}
	return false
}

// named returns the files that declare a type of a namespace. An attribute
// is written without the end of its name: [Audited] is AuditedAttribute.
func (r *scopedFileDependencyResolver) named(namespace, name string) []string {
	if targets := r.types.Get(namespace + "." + name); len(targets) > 0 {
		return targets
	}
	return r.types.Get(namespace + "." + name + "Attribute")
}

var _ dependency.ScopedResolver = (*scopedFileDependencyResolver)(nil)
var _ dependency.StandardLibraryTeller = (*scopedFileDependencyResolver)(nil)

// IsStandardLibrary tells the namespaces of the base class library from the
// ones of a package: System and everything under it.
func (r *scopedFileDependencyResolver) IsStandardLibrary(namespace string) bool {
	return namespace == "System" || strings.HasPrefix(namespace, "System.")
}

func (r *scopedFileDependencyResolver) Resolve(source *pb.File, dep *pb.StmtExternalDependency) ([]string, bool) {
	if source == nil || dep == nil || source.GetProgrammingLanguage() != Language {
		return nil, false
	}

	// Every dependency of a C# file is claimed, resolved or not: the BCL and
	// the NuGet packages sit outside the analyzed scope by design.
	target, name := dep.GetNamespace(), dep.GetClassName()
	own := r.scopeOf(source)
	if target == "" {
		if name == "" {
			return nil, true
		}
		// A name written alone: the first namespace in sight that declares
		// it, the nearest first.
		if !r.mayBeNamed(name) {
			return nil, true
		}
		for _, namespace := range own.visible {
			if targets := r.named(namespace, name); len(targets) > 0 {
				return targets, true
			}
		}
		return nil, true
	}

	// A type is looked up first: `using static Demo.Model.User` and
	// `using U = Demo.Model.User` both name one, and so does a name written
	// with its namespace in the code. A namespace never shares its name
	// with a type in the same scope.
	if name != "" && r.mayBeType(name) {
		// Demo.Model.User written in the code: the type is the name.
		if targets := r.types.Get(target + "." + name); len(targets) > 0 {
			return targets, true
		}
		for _, namespace := range own.visible {
			if targets := r.types.Get(namespace + "." + target + "." + name); len(targets) > 0 {
				return targets, true
			}
		}
	}
	if targets, _ := r.typed(own, target); len(targets) > 0 {
		return targets, true
	}
	// A using whose types the file names is carried by those types.
	// `using Models;` written inside `namespace Shop` is Shop.Models.
	if !r.namespaces.Has(target) {
		for _, namespace := range own.visible {
			if strings.HasSuffix(namespace, "."+target) && r.namespaces.Has(namespace) {
				target = namespace
				break
			}
		}
	}
	// It resolves to them, and not to nothing: a using that leads nowhere
	// in the project is a library.
	if given := own.given[target]; len(given) > 0 {
		return given, true
	}
	return r.namespaces.Get(target), true
}
