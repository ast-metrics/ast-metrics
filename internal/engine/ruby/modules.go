package ruby

import (
	"slices"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// clearEmptyFileNamespace drops the placeholder file namespace the visitor
// opens when ModuleNameFromPath is empty. Real modules are attached by
// promoteModules instead.
func clearEmptyFileNamespace(file *pb.File) {
	if file == nil || file.Stmts == nil || len(file.Stmts.StmtNamespace) != 1 {
		return
	}
	ns := file.Stmts.StmtNamespace[0]
	if ns == nil || ns.Name == nil {
		return
	}
	if ns.Name.Short == "" && ns.Name.Qualified == "" {
		file.Stmts.StmtNamespace = nil
	}
}

type moduleItem struct {
	node *sitter.Node
	ns   *pb.StmtNamespace
}

// promoteModules maps every `module` block onto a StmtNamespace. The shared
// visitor has no module-block hook (unlike classes), so the nesting and the
// reparenting of classes and methods that belong inside are done here.
func promoteModules(file *pb.File, adapter *TreeSitterAdapter, root *sitter.Node) {
	if file == nil || file.Stmts == nil || root == nil || adapter == nil {
		return
	}
	var items []moduleItem
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		if n.IsNamed() && n.Kind() == "module" {
			if ns := newModuleNamespace(file, adapter, n); ns != nil {
				items = append(items, moduleItem{node: n, ns: ns})
			}
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(root)
	if len(items) == 0 {
		return
	}
	sort.SliceStable(items, func(i, j int) bool {
		return len(items[i].ns.Name.Qualified) < len(items[j].ns.Name.Qualified)
	})
	byQ := make(map[string]*pb.StmtNamespace, len(items))
	for _, it := range items {
		byQ[it.ns.Name.Qualified] = it.ns
	}
	for _, it := range items {
		parent := parentModuleQualified(it.ns.Name.Qualified, byQ)
		if parent != nil {
			parent.Stmts.StmtNamespace = append(parent.Stmts.StmtNamespace, it.ns)
			continue
		}
		file.Stmts.StmtNamespace = append(file.Stmts.StmtNamespace, it.ns)
	}
	for _, it := range items {
		reparentClasses(file.Stmts, it.ns)
		reparentFunctions(file.Stmts, it.ns)
		reparentFromClasses(file, it.ns)
	}
	for _, it := range items {
		attachToFile(file.Stmts, it.ns)
	}
}

// attachToFile lists what a module declares in the file too, the way every
// other engine does: what describes a file (its complexity, its volume, the
// functions it holds) is read from there, and the code of a Ruby project sits
// in modules, often nested ones.
func attachToFile(fileStmts *pb.Stmts, ns *pb.StmtNamespace) {
	for _, class := range ns.Stmts.StmtClass {
		if !slices.Contains(fileStmts.StmtClass, class) {
			fileStmts.StmtClass = append(fileStmts.StmtClass, class)
		}
	}
	for _, fn := range ns.Stmts.StmtFunction {
		if !slices.Contains(fileStmts.StmtFunction, fn) {
			fileStmts.StmtFunction = append(fileStmts.StmtFunction, fn)
		}
	}
}

func newModuleNamespace(file *pb.File, adapter *TreeSitterAdapter, n *sitter.Node) *pb.StmtNamespace {
	short, qualified := moduleName(adapter, n)
	if short == "" {
		return nil
	}
	// The qualified name must include the enclosing module/class chain, exactly
	// as moduleClassChain does for the classes and methods declared inside this
	// module. Otherwise a `module A::B` nested in another module or class gets a
	// name that disagrees with the qualified names of its own contents (which
	// include the chain), and the reparenting leaves the module empty while its
	// classes stay in the outer scope.
	if chain := adapter.moduleClassChain(n); chain != "" {
		qualified = adapter.qualify(chain, qualified)
	}
	ns := &pb.StmtNamespace{
		Name:        &pb.Name{Short: short, Qualified: qualified},
		Stmts:       engine.FactoryStmts(),
		Location:    locationOfNode(n),
		LinesOfCode: moduleLinesOfCode(adapter, n),
	}
	if body := n.ChildByFieldName("body"); body != nil {
		claimModuleBodyDeps(file, adapter, body, ns)
	}
	return ns
}

func moduleLinesOfCode(adapter *TreeSitterAdapter, n *sitter.Node) *pb.LinesOfCode {
	if adapter == nil || n == nil || adapter.src == nil {
		return &pb.LinesOfCode{}
	}
	lines := engine.SplitSourceLines(adapter.src)
	idx := engine.NewLineIndex(lines, adapter.CommentSyntax())
	start := int(n.StartPosition().Row) + 1
	end := int(n.EndPosition().Row) + 1
	return idx.Count(start, end)
}

func parentModuleQualified(q string, byQ map[string]*pb.StmtNamespace) *pb.StmtNamespace {
	best := ""
	for cand := range byQ {
		if cand == q {
			continue
		}
		if strings.HasPrefix(q, cand+"::") && len(cand) > len(best) {
			best = cand
		}
	}
	if best == "" {
		return nil
	}
	return byQ[best]
}

// claimModuleBodyDeps attaches type references in a module body to that module
// (From set), since the shared visitor has no module scope.
func claimModuleBodyDeps(file *pb.File, adapter *TreeSitterAdapter, body *sitter.Node, ns *pb.StmtNamespace) {
	if file == nil || adapter == nil || body == nil || ns == nil || ns.Name == nil || ns.Stmts == nil {
		return
	}
	from := ns.Name.Qualified
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		switch n.Kind() {
		case "class", "module", "method", "singleton_method":
			return
		}
		for _, it := range adapter.Imports(n) {
			if it.Form != "" && it.Name == "" {
				continue
			}
			ns.Stmts.StmtExternalDependencies = append(ns.Stmts.StmtExternalDependencies, &pb.StmtExternalDependency{
				ClassName: it.Name,
				Namespace: it.Module,
				From:      from,
			})
			removeConflictingDep(file, it.Name, it.Module, from)
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(body)
}

func removeConflictingDep(file *pb.File, className, namespace, moduleFrom string) {
	if file == nil || file.Stmts == nil {
		return
	}
	removeMatchingDep(file.Stmts, className, namespace, "")
	for scope := parentScope(moduleFrom); scope != ""; scope = parentScope(scope) {
		for _, class := range engine.GetClassesInFile(file) {
			if class == nil || class.Name == nil || class.Stmts == nil {
				continue
			}
			if class.Name.Qualified != scope && class.Name.Short != scope {
				continue
			}
			removeMatchingDep(class.Stmts, className, namespace, scope)
		}
	}
}

func removeMatchingDep(stmts *pb.Stmts, className, namespace, from string) {
	if stmts == nil {
		return
	}
	kept := stmts.StmtExternalDependencies[:0]
	for _, dep := range stmts.StmtExternalDependencies {
		if dep == nil {
			continue
		}
		if dep.From == from && dep.ClassName == className && dep.Namespace == namespace && dep.FunctionName == "" {
			continue
		}
		kept = append(kept, dep)
	}
	stmts.StmtExternalDependencies = kept
}

func parentScope(q string) string {
	if i := strings.LastIndex(q, "::"); i >= 0 {
		return q[:i]
	}
	return ""
}

func moduleName(adapter *TreeSitterAdapter, n *sitter.Node) (short, qualified string) {
	name := n.ChildByFieldName("name")
	if name == nil {
		return "", ""
	}
	if name.Kind() == "scope_resolution" {
		return adapter.constLeaf(name), adapter.scopePath(name)
	}
	short = adapter.constLeaf(name)
	return short, short
}

func classBelongs(q, nsQ string) bool {
	return q == nsQ || strings.HasPrefix(q, nsQ+"::")
}

// functionBelongs reports a method qualified as ns.short (or ns::short), not a
// method of a nested type such as ns::Other.method.
func functionBelongs(q, nsQ string) bool {
	if q == nsQ {
		return true
	}
	for _, sep := range []string{".", "::"} {
		prefix := nsQ + sep
		if !strings.HasPrefix(q, prefix) {
			continue
		}
		rest := q[len(prefix):]
		if rest != "" && !strings.Contains(rest, ".") && !strings.Contains(rest, "::") {
			return true
		}
	}
	return false
}

func reparentClasses(fileStmts *pb.Stmts, ns *pb.StmtNamespace) {
	if fileStmts == nil || ns == nil || ns.Name == nil {
		return
	}
	nsQ := ns.Name.Qualified
	kept := fileStmts.StmtClass[:0]
	for _, class := range fileStmts.StmtClass {
		if class == nil || class.Name == nil {
			kept = append(kept, class)
			continue
		}
		if classBelongs(class.Name.Qualified, nsQ) {
			placeClass(ns, class)
			continue
		}
		kept = append(kept, class)
	}
	fileStmts.StmtClass = kept
	for _, inner := range ns.Stmts.StmtNamespace {
		reparentClasses(fileStmts, inner)
		keptInner := ns.Stmts.StmtClass[:0]
		for _, class := range ns.Stmts.StmtClass {
			if class == nil || class.Name == nil {
				keptInner = append(keptInner, class)
				continue
			}
			if classBelongs(class.Name.Qualified, inner.Name.Qualified) {
				placeClass(inner, class)
				continue
			}
			keptInner = append(keptInner, class)
		}
		ns.Stmts.StmtClass = keptInner
	}
}

func placeClass(ns *pb.StmtNamespace, class *pb.StmtClass) {
	if ns == nil || class == nil {
		return
	}
	for _, existing := range ns.Stmts.StmtClass {
		if existing == class {
			return
		}
	}
	ns.Stmts.StmtClass = append(ns.Stmts.StmtClass, class)
}

func reparentFunctions(fileStmts *pb.Stmts, ns *pb.StmtNamespace) {
	if fileStmts == nil || ns == nil || ns.Name == nil {
		return
	}
	nsQ := ns.Name.Qualified
	kept := fileStmts.StmtFunction[:0]
	for _, fn := range fileStmts.StmtFunction {
		if fn == nil || fn.Name == nil {
			kept = append(kept, fn)
			continue
		}
		if functionBelongs(fn.Name.Qualified, nsQ) {
			placeFunction(ns, fn)
			continue
		}
		kept = append(kept, fn)
	}
	fileStmts.StmtFunction = kept
	for _, inner := range ns.Stmts.StmtNamespace {
		reparentFunctions(fileStmts, inner)
		keptInner := ns.Stmts.StmtFunction[:0]
		for _, fn := range ns.Stmts.StmtFunction {
			if fn == nil || fn.Name == nil {
				keptInner = append(keptInner, fn)
				continue
			}
			if functionBelongs(fn.Name.Qualified, inner.Name.Qualified) {
				placeFunction(inner, fn)
				continue
			}
			keptInner = append(keptInner, fn)
		}
		ns.Stmts.StmtFunction = keptInner
	}
}

func reparentFromClasses(file *pb.File, ns *pb.StmtNamespace) {
	if file == nil || ns == nil || ns.Name == nil {
		return
	}
	nsQ := ns.Name.Qualified
	for _, class := range engine.GetClassesInFile(file) {
		if class == nil || class.Stmts == nil || class.Name == nil {
			continue
		}
		if classBelongs(class.Name.Qualified, nsQ) {
			continue
		}
		keptFn := class.Stmts.StmtFunction[:0]
		for _, fn := range class.Stmts.StmtFunction {
			if fn == nil || fn.Name == nil {
				keptFn = append(keptFn, fn)
				continue
			}
			if functionBelongs(fn.Name.Qualified, nsQ) {
				placeFunction(ns, fn)
				continue
			}
			keptFn = append(keptFn, fn)
		}
		class.Stmts.StmtFunction = keptFn

		keptClass := class.Stmts.StmtClass[:0]
		for _, nested := range class.Stmts.StmtClass {
			if nested == nil || nested.Name == nil {
				keptClass = append(keptClass, nested)
				continue
			}
			if classBelongs(nested.Name.Qualified, nsQ) {
				placeClass(ns, nested)
				continue
			}
			keptClass = append(keptClass, nested)
		}
		class.Stmts.StmtClass = keptClass
	}
}

func placeFunction(ns *pb.StmtNamespace, fn *pb.StmtFunction) {
	if ns == nil || fn == nil {
		return
	}
	for _, existing := range ns.Stmts.StmtFunction {
		if existing == fn {
			return
		}
	}
	ns.Stmts.StmtFunction = append(ns.Stmts.StmtFunction, fn)
}

func locationOfNode(n *sitter.Node) *pb.StmtLocationInFile {
	if n == nil {
		return nil
	}
	return &pb.StmtLocationInFile{
		StartLine:    int32(n.StartPosition().Row) + 1,
		EndLine:      int32(n.EndPosition().Row) + 1,
		StartFilePos: int32(n.StartByte()),
		EndFilePos:   int32(n.EndByte()),
	}
}
