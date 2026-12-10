package deps

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/dependency"
	"github.com/ast-metrics/ast-metrics/internal/engine/typescript/module"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// FileDependencyResolver owns TypeScript module resolution. The project-level
// analyzer only consumes its language-neutral Resolver contract.
type FileDependencyResolver struct{}

var _ dependency.Resolver = (*FileDependencyResolver)(nil)

func NewFileDependencyResolver() *FileDependencyResolver {
	return &FileDependencyResolver{}
}

func (r *FileDependencyResolver) ForFiles(files []*pb.File) dependency.ScopedResolver {
	index := newModuleIndex()
	moduleDependencies := make(map[*pb.File]map[dependencyIdentity]struct{})
	packages := module.NewCache()
	rootOf := make(map[string]string)
	anchored := make(map[string][]string)
	project := newWorkspace(index)
	declares := make(map[string]map[string]struct{})
	forwards := make(map[string][]forward)
	for _, file := range files {
		if file == nil || file.GetProgrammingLanguage() != "TypeScript" {
			continue
		}
		path := file.GetPath()
		index.add(path)
		project.addFile(path)
		moduleDependencies[file] = dependenciesAttachedToModules(file)
		declares[path] = declaredIn(file)
		for identity := range moduleDependencies[file] {
			forwards[path] = append(forwards[path], forward{module: identity.namespace, name: identity.className})
		}
		sort.Slice(forwards[path], func(i, j int) bool {
			if forwards[path][i].module != forwards[path][j].module {
				return forwards[path][i].module < forwards[path][j].module
			}
			return forwards[path][i].name < forwards[path][j].name
		})
		if location, located := packages.Locate(path); located {
			project.addRoot(location.Root)
			rootOf[path] = location.Root
			key := anchoredKey(location.Root, location.Module)
			anchored[key] = append(anchored[key], path)
		}
	}
	index.sort()
	for key := range anchored {
		sort.Strings(anchored[key])
	}
	return &scopedFileDependencyResolver{
		modules:            index,
		moduleDependencies: moduleDependencies,
		rootOf:             rootOf,
		anchored:           anchored,
		project:            project,
		declares:           declares,
		forwards:           forwards,
		projectDirs:        make(map[string]bool),
	}
}

type scopedFileDependencyResolver struct {
	modules            *moduleIndex
	moduleDependencies map[*pb.File]map[dependencyIdentity]struct{}
	// rootOf is the root of the package each file belongs to, and anchored
	// maps a module named from that root ("src/log/logger") onto its files.
	rootOf   map[string]string
	anchored map[string][]string
	// project knows the packages of the workspace and the aliases of the
	// compiler; declares lists what each file declares, and forwards what it
	// imports or exports again, to follow a name through a barrel.
	project  *workspace
	declares map[string]map[string]struct{}
	forwards map[string][]forward
	// projectDirs remembers whether the first segment of a module names a
	// directory of the package, once looked up on disk.
	projectDirs map[string]bool
	mutex       sync.Mutex
}

var _ dependency.ScopedResolver = (*scopedFileDependencyResolver)(nil)
var _ dependency.LibraryTeller = (*scopedFileDependencyResolver)(nil)

func anchoredKey(root, module string) string {
	return root + "\x00" + module
}

// IsLibrary tells a package from a module of the project that resolved to
// nothing: the engine anchors a relative import to the root of the package,
// so "src/styles.css" and a source file left out of the analysis both name
// a directory of the package, where "react" and "@scope/name" name none.
func (r *scopedFileDependencyResolver) IsLibrary(source *pb.File, specifier string) bool {
	root := r.rootOf[source.GetPath()]
	if root == "" || isRelativeSpecifier(specifier) {
		return true
	}
	first := specifier
	if i := strings.IndexByte(first, '/'); i >= 0 {
		first = first[:i]
	}
	r.mutex.Lock()
	_, aliased := r.project.aliased(source.GetPath(), specifier)
	_, packaged := r.project.inPackage(specifier)
	r.mutex.Unlock()
	if aliased || packaged {
		return false
	}
	if first == "" || strings.HasPrefix(first, "@") || strings.Contains(first, ":") {
		return true
	}
	key := anchoredKey(root, first)
	r.mutex.Lock()
	defer r.mutex.Unlock()
	isDir, known := r.projectDirs[key]
	if !known {
		info, err := os.Stat(filepath.Join(root, first))
		isDir = err == nil && info.IsDir()
		r.projectDirs[key] = isDir
	}
	return !isDir
}

// Resolve owns every dependency of a TypeScript file. A name reaches another
// file only through an import, so a dependency resolves through the module
// it was imported from or not at all: matching it by name against the rest of
// the project would bind it to an unrelated class that happens to share it.
func (r *scopedFileDependencyResolver) Resolve(source *pb.File, dep *pb.StmtExternalDependency) ([]string, bool) {
	if source == nil || dep == nil || source.GetProgrammingLanguage() != "TypeScript" {
		return nil, false
	}
	specifier := dep.GetNamespace()
	if specifier == "" {
		return nil, true
	}
	target := r.module(source.GetPath(), specifier)
	if target == "" {
		return nil, true
	}
	targets := []string{target}
	// A barrel hands over what other files declare: the dependency is on
	// the file that declares the name too.
	if name := dep.GetClassName(); name != "" {
		if declaring := r.declaring(target, name); declaring != "" && declaring != target {
			targets = append(targets, declaring)
		}
	}
	return targets, true
}

// module resolves a specifier written in a file to the file it names.
func (r *scopedFileDependencyResolver) module(from, specifier string) string {
	root := r.rootOf[from]
	// The engine anchors a relative import to the root of the package, so
	// "../log/logger" reaches here as "src/log/logger", and the index of the
	// root as ".": in a located file a lone dot is never the directory of
	// the file.
	if root != "" && specifier == "." {
		if targets := r.anchored[anchoredKey(root, specifier)]; len(targets) > 0 {
			return targets[0]
		}
	}
	if target := r.modules.resolveRelative(from, specifier); target != "" {
		return target
	}
	if root != "" {
		if targets := r.anchored[anchoredKey(root, specifier)]; len(targets) > 0 {
			return targets[0]
		}
	}
	if isRelativeSpecifier(specifier) {
		return ""
	}
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if target, known := r.project.aliased(from, specifier); known {
		return target
	}
	target, _ := r.project.inPackage(specifier)
	return target
}

// forward is a name a file imports or exports again from a module; an empty
// name stands for everything the module exports.
type forward struct{ module, name string }

// declaring follows a name from a file through what it forwards, to the file
// that declares it. It returns nothing when the name is declared where it
// was imported from, or by something this reading does not index.
func (r *scopedFileDependencyResolver) declaring(file, name string) string {
	seen := map[string]bool{file: true}
	level := []string{file}
	for depth := 0; depth < 6 && len(level) > 0; depth++ {
		var next []string
		for _, current := range level {
			if _, declared := r.declares[current][name]; declared {
				if depth == 0 {
					return ""
				}
				return current
			}
			for _, forwarded := range r.forwards[current] {
				if forwarded.name != "" && forwarded.name != name {
					continue
				}
				target := r.module(current, forwarded.module)
				if target == "" || seen[target] {
					continue
				}
				seen[target] = true
				next = append(next, target)
			}
		}
		level = next
	}
	return ""
}

// declaredIn lists the names a file declares.
func declaredIn(file *pb.File) map[string]struct{} {
	names := make(map[string]struct{})
	add := func(name *pb.Name) {
		if name != nil && name.GetShort() != "" {
			names[name.GetShort()] = struct{}{}
		}
	}
	for _, class := range engine.GetClassesInFile(file) {
		add(class.GetName())
	}
	for _, declared := range engine.GetInterfacesInFile(file) {
		add(declared.GetName())
	}
	for _, function := range engine.GetFunctionsInFile(file) {
		add(function.GetName())
	}
	return names
}

type dependencyIdentity struct {
	namespace    string
	className    string
	functionName string
	from         string
}

func identityOf(dep *pb.StmtExternalDependency) dependencyIdentity {
	return dependencyIdentity{
		namespace:    dep.GetNamespace(),
		className:    dep.GetClassName(),
		functionName: dep.GetFunctionName(),
		from:         dep.GetFrom(),
	}
}

// The tree-sitter visitor attaches TypeScript imports and re-exports to their
// namespace. This identifies module dependencies without changing the shared
// protobuf model or confusing them with class references synthesized later.
func dependenciesAttachedToModules(file *pb.File) map[dependencyIdentity]struct{} {
	dependencies := make(map[dependencyIdentity]struct{})
	if file == nil || file.Stmts == nil {
		return dependencies
	}
	for _, namespace := range file.Stmts.GetStmtNamespace() {
		if namespace == nil || namespace.Stmts == nil {
			continue
		}
		for _, dep := range namespace.Stmts.GetStmtExternalDependencies() {
			if dep != nil {
				dependencies[identityOf(dep)] = struct{}{}
			}
		}
	}
	return dependencies
}

// Longer suffixes come first so declarations lose ".d.ts", not just ".ts".
var resolveExtensions = []string{
	".d.mts", ".d.cts", ".d.ts",
	".mts", ".cts", ".tsx", ".ts",
	".jsx", ".js", ".mjs", ".cjs", ".vue",
}

var extensionPriorities = map[string]int{
	".ts": 0, ".tsx": 1, ".mts": 2, ".cts": 3,
	".d.ts": 4, ".d.mts": 5, ".d.cts": 6,
	".js": 7, ".jsx": 8, ".mjs": 9, ".cjs": 10, ".vue": 11,
}

func resolveExtension(path string) string {
	for _, extension := range resolveExtensions {
		if strings.HasSuffix(path, extension) {
			return extension
		}
	}
	return ""
}

func stripResolveExtension(path string) string {
	return strings.TrimSuffix(path, resolveExtension(path))
}

type moduleCandidate struct {
	path      string
	extension string
	priority  int
	indexFile bool
}

// moduleIndex keeps every candidate instead of silently overwriting
// collisions such as foo.ts/foo.tsx. Sorting makes resolution independent of
// the parser's concurrent file order.
type moduleIndex struct {
	exact      map[string][]string
	candidates map[string][]moduleCandidate
}

func newModuleIndex() *moduleIndex {
	return &moduleIndex{
		exact:      make(map[string][]string),
		candidates: make(map[string][]moduleCandidate),
	}
}

func (index *moduleIndex) add(path string) {
	cleanPath := filepath.Clean(path)
	extension := resolveExtension(cleanPath)
	if extension == "" {
		return
	}
	if !containsPath(index.exact[cleanPath], path) {
		index.exact[cleanPath] = append(index.exact[cleanPath], path)
	}

	modulePath := stripResolveExtension(cleanPath)
	index.addCandidate(modulePath, moduleCandidate{
		path:      path,
		extension: extension,
		priority:  extensionPriority(extension),
	})
	if filepath.Base(modulePath) == "index" {
		index.addCandidate(filepath.Dir(modulePath), moduleCandidate{
			path:      path,
			extension: extension,
			priority:  extensionPriority(extension),
			indexFile: true,
		})
	}
}

func (index *moduleIndex) addCandidate(modulePath string, candidate moduleCandidate) {
	for _, existing := range index.candidates[modulePath] {
		if existing.path == candidate.path {
			return
		}
	}
	index.candidates[modulePath] = append(index.candidates[modulePath], candidate)
}

func containsPath(paths []string, path string) bool {
	for _, existing := range paths {
		if existing == path {
			return true
		}
	}
	return false
}

func (index *moduleIndex) sort() {
	for cleanPath := range index.exact {
		sort.Strings(index.exact[cleanPath])
	}
	for modulePath, candidates := range index.candidates {
		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i].indexFile != candidates[j].indexFile {
				return !candidates[i].indexFile
			}
			if candidates[i].priority != candidates[j].priority {
				return candidates[i].priority < candidates[j].priority
			}
			return candidates[i].path < candidates[j].path
		})
		index.candidates[modulePath] = candidates
	}
}

func extensionPriority(extension string) int {
	if priority, found := extensionPriorities[extension]; found {
		return priority
	}
	return len(resolveExtensions)
}

func isRelativeSpecifier(specifier string) bool {
	return specifier == "." || specifier == ".." ||
		strings.HasPrefix(specifier, "./") || strings.HasPrefix(specifier, "../")
}

func (index *moduleIndex) resolveRelative(fromPath, specifier string) string {
	if !isRelativeSpecifier(specifier) {
		return ""
	}
	joined := filepath.Clean(filepath.Join(filepath.Dir(fromPath), specifier))
	requestedExtension := resolveExtension(joined)
	if requestedExtension != "" {
		if exact := index.exact[joined]; len(exact) > 0 {
			return exact[0]
		}
	}
	for _, candidate := range index.candidates[stripResolveExtension(joined)] {
		if requestedExtension == "" || isExtensionSubstitution(requestedExtension, candidate.extension) {
			return candidate.path
		}
	}
	return ""
}

// TypeScript substitutes source extensions when emitted JavaScript paths are
// imported. Other explicit extensions (notably .vue) must match exactly.
func isExtensionSubstitution(requested, candidate string) bool {
	switch requested {
	case ".js":
		return candidate == ".ts" || candidate == ".tsx" || candidate == ".d.ts"
	case ".jsx":
		return candidate == ".tsx" || candidate == ".d.ts"
	case ".mjs":
		return candidate == ".mts" || candidate == ".d.mts"
	case ".cjs":
		return candidate == ".cts" || candidate == ".d.cts"
	default:
		return false
	}
}
