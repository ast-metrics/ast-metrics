package ruby

import (
	"sort"
	"strings"

	engine "github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// builder turns a Prism tree into the shared statement model.
//
// Decisions follow internal/engine/treesitter/decision.go and cognitive.go:
// the engine records the same kinds, and the analyzers apply the weights.
// A block or a lambda stays inside the method that holds it. A nested def is
// a method of its own.
type builder struct {
	file       *pb.File
	src        []byte
	lines      []string
	lineIndex  *engine.LineIndex
	marks      []bool
	namespaces []*pb.StmtNamespace
	classes    []*pb.StmtClass
	fn         *pb.StmtFunction
	cognitive  int32
}

func buildFile(path string, src []byte, root *pnode, parseErrors []string) *pb.File {
	lines := engine.SplitSourceLines(src)
	b := &builder{
		file: &pb.File{
			Path:                path,
			ProgrammingLanguage: Language,
			Stmts:               engine.FactoryStmts(),
			Errors:              parseErrors,
		},
		src:   src,
		lines: lines,
		lineIndex: engine.NewLineIndex(lines, engine.CommentSyntax{
			Line:         []string{"#"},
			BlockOpen:    "=begin",
			BlockClose:   "=end",
			BlockAtStart: true,
			Quote:        []rune{'"', '\''},
		}),
		marks: make([]bool, len(lines)+1),
	}
	if root != nil {
		b.walk(root, 0)
	}
	loc := b.lineIndex.Count(1, len(lines))
	loc.LogicalLinesOfCode = b.countMarks(1, len(lines))
	b.file.LinesOfCode = loc
	b.file.IsTest = isTestPath(path)
	return b.file
}

func isTestPath(path string) bool {
	base := strings.ToLower(path)
	return strings.HasSuffix(base, "_test.rb") || strings.HasSuffix(base, "_spec.rb")
}

func (b *builder) walk(n *pnode, nesting int32) {
	if n == nil {
		return
	}
	switch n.T {
	case "def_node":
		b.funcNode(n)
	case "class_node":
		b.classNode(n)
	case "module_node":
		b.moduleNode(n)
	case "singleton_class_node":
		b.walk(n.one("body"), nesting)
	case "if_node":
		if n.Ifkw {
			b.ifNode(n, nesting, false)
		} else {
			b.ternary(n, nesting)
		}
	case "unless_node":
		b.ifNode(n, nesting, false)
	case "while_node", "until_node", "for_node":
		b.loop(n, nesting)
	case "case_node", "case_match_node":
		b.switchNode(n, nesting)
	case "begin_node":
		b.beginNode(n, nesting)
	case "rescue_modifier_node":
		b.rescueModifier(n, nesting)
	case "and_node", "or_node":
		b.logical(n, nesting)
	case "call_node", "call_operator_write_node", "call_and_write_node", "call_or_write_node":
		b.call(n, nesting)
	case "constant_read_node", "constant_path_node":
		b.constant(n)
	case "parentheses_node":
		b.walk(n.one("body"), nesting)
	case "parameters_node", "arguments_node":
		b.recordCommas(n)
		b.walkKids(n, nesting)
	case "return_node", "break_node", "next_node", "redo_node", "retry_node", "yield_node":
		b.op(strings.TrimSuffix(n.T, "_node"))
		b.walkKids(n, nesting)
	default:
		b.harvest(n)
		b.walkKids(n, nesting)
	}
}

func (b *builder) walkKids(n *pnode, nesting int32) {
	for _, key := range childKeys(n) {
		for _, child := range n.list(key) {
			b.walk(child, nesting)
		}
	}
}

// childKeys lists n's child keys in a stable order, skipping the ones the
// caller walks itself. Ranging the kids map directly is random.
func childKeys(n *pnode, skip ...string) []string {
	if n == nil {
		return nil
	}
	skipped := make(map[string]bool, len(skip))
	for _, key := range skip {
		skipped[key] = true
	}
	keys := make([]string, 0, len(n.kids))
	for key := range n.kids {
		if !skipped[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func (b *builder) funcNode(n *pnode) {
	short := n.Name
	if short == "" {
		short = "anonymous"
	}
	qualified := short
	if class := b.curClass(); class != nil && class.Name != nil {
		qualified = class.Name.Qualified + "." + short
	} else if ns := b.curNamespace(); ns != nil && ns.Name != nil {
		qualified = ns.Name.Qualified + "." + short
	}
	fn := &pb.StmtFunction{
		Name:        &pb.Name{Short: short, Qualified: qualified},
		Stmts:       engine.FactoryStmts(),
		Location:    locationOf(n),
		LinesOfCode: b.lineIndex.Count(n.SL, n.EL),
	}
	b.collectParams(n.one("parameters"), fn)

	outerFn, outerCog := b.fn, b.cognitive
	outerClass := b.curClass()
	outerNs := b.curNamespace()
	b.fn = fn
	b.cognitive = 0
	b.walk(n.one("parameters"), 0)
	if body := n.one("body"); body != nil {
		b.statementList(body, 0)
	}
	score := b.cognitive
	fn.CognitiveComplexity = &score
	fn.LinesOfCode.LogicalLinesOfCode = b.countOwnedMarks(n)
	b.fn = outerFn
	b.cognitive = outerCog
	b.attachFunction(fn, outerFn, outerClass, outerNs)
}

func (b *builder) moduleNode(n *pnode) {
	short, qualified := className(n)
	if short == "" {
		short = "anonymous"
		qualified = short
	}
	if !strings.Contains(qualified, "::") {
		if ns := b.curNamespace(); ns != nil && ns.Name != nil && ns.Name.Qualified != "" {
			qualified = ns.Name.Qualified + "::" + short
		}
	}
	ns := &pb.StmtNamespace{
		Name:        &pb.Name{Short: short, Qualified: qualified},
		Stmts:       engine.FactoryStmts(),
		Location:    locationOf(n),
		LinesOfCode: b.lineIndex.Count(n.SL, n.EL),
	}
	b.attachNamespace(ns)
	b.namespaces = append(b.namespaces, ns)
	if body := n.one("body"); body != nil {
		b.memberList(body)
	}
	ns.LinesOfCode.LogicalLinesOfCode = b.countMarks(n.SL, n.EL)
	b.namespaces = b.namespaces[:len(b.namespaces)-1]
}

func (b *builder) classNode(n *pnode) {
	short, qualified := className(n)
	if short == "" {
		short = "anonymous"
		qualified = short
	}
	if !strings.Contains(qualified, "::") {
		if class := b.curClass(); class != nil && class.Name != nil && class.Name.Qualified != "" {
			qualified = class.Name.Qualified + "::" + short
		} else if ns := b.curNamespace(); ns != nil && ns.Name != nil && ns.Name.Qualified != "" {
			qualified = ns.Name.Qualified + "::" + short
		}
	}
	class := &pb.StmtClass{
		Name:        &pb.Name{Short: short, Qualified: qualified},
		Stmts:       engine.FactoryStmts(),
		Location:    locationOf(n),
		LinesOfCode: b.lineIndex.Count(n.SL, n.EL),
	}
	outer := b.curClass()
	b.attachClass(class, outer)
	b.classes = append(b.classes, class)
	if super := n.one("superclass"); super != nil {
		namespace, name := constRef(super)
		if name != "" {
			full := name
			if namespace != "" {
				full = namespace + "::" + name
			}
			class.Extends = append(class.Extends, &pb.Name{Short: name, Qualified: full})
			b.addDep(namespace, name)
		}
	}
	if body := n.one("body"); body != nil {
		b.memberList(body)
	}
	class.LinesOfCode.LogicalLinesOfCode = b.countMarks(n.SL, n.EL)
	b.classes = b.classes[:len(b.classes)-1]
}

func (b *builder) memberList(n *pnode) {
	if n == nil {
		return
	}
	if n.T != "statements_node" {
		b.walk(n, 0)
		return
	}
	// A class or module body declares members. Assignments and calls there
	// are not instructions; methods and nested classes are walked so they
	// still produce scopes.
	for _, child := range n.list("body") {
		b.walk(child, 0)
	}
}

func (b *builder) statementList(n *pnode, nesting int32) {
	if n == nil {
		return
	}
	if n.T != "statements_node" {
		b.walk(n, nesting)
		return
	}
	for _, child := range n.list("body") {
		if child == nil {
			continue
		}
		if !b.skipMark(child) {
			b.mark(child)
		}
		b.walk(child, nesting)
	}
}

func (b *builder) skipMark(n *pnode) bool {
	switch n.T {
	case "def_node", "class_node", "module_node", "singleton_class_node":
		return true
	case "call_node":
		return b.fn == nil && isRequire(n)
	default:
		return false
	}
}

func (b *builder) ifNode(n *pnode, nesting int32, elsif bool) {
	if n.T == "unless_node" {
		b.op("unless")
	} else {
		b.op("if")
	}
	if elsif {
		b.addElseIf(n)
		b.cognitive += 1
		b.mark(n)
	} else {
		b.addIf(n)
		b.cognitive += 1 + nesting
	}
	b.walk(n.one("predicate"), nesting)
	b.statementList(n.one("statements"), nesting+1)
	sub := n.one("subsequent")
	if sub == nil {
		return
	}
	if (sub.T == "if_node" && sub.Ifkw) || sub.T == "unless_node" {
		b.ifNode(sub, nesting, true)
		return
	}
	if sub.T == "else_node" {
		b.elseNode(sub, nesting)
		return
	}
	b.walk(sub, nesting+1)
}

func (b *builder) elseNode(n *pnode, nesting int32) {
	b.target().StmtDecisionElse = append(b.target().StmtDecisionElse, &pb.StmtDecisionElse{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
	b.cognitive += 1
	b.statementList(n.one("statements"), nesting+1)
}

func (b *builder) ternary(n *pnode, nesting int32) {
	b.target().StmtDecisionTernary = append(b.target().StmtDecisionTernary, &pb.StmtDecisionTernary{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
	b.cognitive += 1 + nesting
	b.walk(n.one("predicate"), nesting+1)
	b.expressionList(n.one("statements"), nesting+1)
	if sub := n.one("subsequent"); sub != nil {
		if sub.T == "else_node" {
			b.expressionList(sub.one("statements"), nesting+1)
		} else {
			b.walk(sub, nesting+1)
		}
	}
}

func (b *builder) expressionList(n *pnode, nesting int32) {
	if n == nil {
		return
	}
	if n.T != "statements_node" {
		b.walk(n, nesting)
		return
	}
	for _, child := range n.list("body") {
		b.walk(child, nesting)
	}
}

func (b *builder) loop(n *pnode, nesting int32) {
	b.target().StmtLoop = append(b.target().StmtLoop, &pb.StmtLoop{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
	b.cognitive += 1 + nesting
	switch n.T {
	case "while_node":
		b.op("while")
	case "until_node":
		b.op("until")
	case "for_node":
		b.op("for")
	}
	known := []string{"predicate", "index", "collection"}
	for _, key := range known {
		for _, child := range n.list(key) {
			b.walk(child, nesting+1)
		}
	}
	for _, key := range childKeys(n, append(known, "statements")...) {
		for _, child := range n.list(key) {
			b.walk(child, nesting+1)
		}
	}
	b.statementList(n.one("statements"), nesting+1)
}

func (b *builder) switchNode(n *pnode, nesting int32) {
	b.target().StmtDecisionSwitch = append(b.target().StmtDecisionSwitch, &pb.StmtDecisionSwitch{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
	b.cognitive += 1 + nesting
	b.op("case")
	b.walk(n.one("predicate"), nesting+1)
	for _, arm := range n.list("conditions") {
		b.arm(arm, nesting+1)
	}
	if elseNode := n.one("else_clause"); elseNode != nil {
		// The else of a case is the fallback path: it adds no branch and no
		// cognitive score. Its body is still nested inside the case.
		b.statementList(elseNode.one("statements"), nesting+1)
	}
}

func (b *builder) arm(n *pnode, nesting int32) {
	b.target().StmtDecisionCase = append(b.target().StmtDecisionCase, &pb.StmtDecisionCase{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
	if n.T == "when_node" {
		b.op("when")
	}
	known := []string{"conditions", "pattern"}
	for _, key := range known {
		for _, child := range n.list(key) {
			b.walk(child, nesting)
		}
	}
	for _, key := range childKeys(n, append(known, "statements")...) {
		for _, child := range n.list(key) {
			b.walk(child, nesting)
		}
	}
	b.statementList(n.one("statements"), nesting)
}

func (b *builder) beginNode(n *pnode, nesting int32) {
	b.statementList(n.one("statements"), nesting)
	if rescue := n.one("rescue_clause"); rescue != nil {
		b.rescueChain(rescue, nesting)
	}
	if elseNode := n.one("else_clause"); elseNode != nil {
		b.cognitive += 1
		b.statementList(elseNode.one("statements"), nesting+1)
	}
	b.walk(n.one("ensure_clause"), nesting)
}

func (b *builder) rescueChain(n *pnode, nesting int32) {
	if n == nil || n.T != "rescue_node" {
		b.walk(n, nesting)
		return
	}
	b.target().StmtDecisionCatch = append(b.target().StmtDecisionCatch, &pb.StmtDecisionCatch{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
	b.cognitive += 1 + nesting
	b.op("rescue")
	known := []string{"exceptions", "reference"}
	for _, key := range known {
		for _, child := range n.list(key) {
			b.walk(child, nesting+1)
		}
	}
	for _, key := range childKeys(n, append(known, "statements", "subsequent")...) {
		for _, child := range n.list(key) {
			b.walk(child, nesting+1)
		}
	}
	b.statementList(n.one("statements"), nesting+1)
	// The next rescue is a sibling handler, not a nested one.
	if next := n.one("subsequent"); next != nil {
		b.rescueChain(next, nesting)
	}
}

func (b *builder) rescueModifier(n *pnode, nesting int32) {
	b.target().StmtDecisionCatch = append(b.target().StmtDecisionCatch, &pb.StmtDecisionCatch{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
	b.cognitive += 1 + nesting
	b.op("rescue")
	b.walk(n.one("expression"), nesting+1)
	b.walk(n.one("rescue_expression"), nesting+1)
}

func (b *builder) logical(n *pnode, nesting int32) {
	b.target().StmtDecisionLogical = append(b.target().StmtDecisionLogical, &pb.StmtDecisionLogical{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
		Operator: n.Op,
	})
	if !insideLogical(n) {
		b.cognitive += operatorRuns(n)
	}
	if n.Op != "" {
		b.op(n.Op)
	}
	b.walk(n.one("left"), nesting)
	b.walk(n.one("right"), nesting)
}

func (b *builder) call(n *pnode, nesting int32) {
	if n.one("receiver") == nil && isRequire(n) {
		if spec := stringArg(n); spec != "" {
			b.addRequire(n.Name, spec)
		}
	}
	// "()" is the call itself. "." is attribute access. "&." is a different
	// operator and must not be reported as ".". An identifier or constant
	// callee is a method call, not an operator; symbolic names (+, ==, []) stay.
	if n.Paren {
		b.op("()")
	}
	if n.CallOp == "." {
		b.op(".")
	}
	if n.Name != "" {
		if operatorName(n.Name) {
			b.op(n.Name)
		} else if b.fn != nil {
			b.fn.MethodCalls = append(b.fn.MethodCalls, &pb.StmtMethodCall{Name: n.Name})
		}
	}
	if n.Op != "" && n.Op != n.Name {
		b.op(n.Op)
	}
	b.walkKids(n, nesting)
}

func (b *builder) constant(n *pnode) {
	namespace, name := constRef(n)
	if name == "" {
		return
	}
	b.operand(name)
	b.addDep(namespace, name)
}

func (b *builder) harvest(n *pnode) {
	switch n.T {
	case "local_variable_read_node", "local_variable_write_node", "local_variable_target_node",
		"local_variable_operator_write_node", "local_variable_and_write_node", "local_variable_or_write_node",
		"it_local_variable_read_node":
		b.operand(n.Name)
		if n.Name == "" && n.T == "it_local_variable_read_node" {
			b.operand("it")
		}
	case "instance_variable_read_node", "instance_variable_write_node", "instance_variable_target_node",
		"instance_variable_operator_write_node", "instance_variable_and_write_node", "instance_variable_or_write_node":
		b.operand(strings.TrimPrefix(n.Name, "@"))
	case "class_variable_read_node", "class_variable_write_node", "class_variable_target_node":
		b.operand(n.Name)
	case "global_variable_read_node", "global_variable_write_node":
		b.operand(n.Name)
	}
	if n.Op != "" {
		b.op(n.Op)
	}
}

// paramChildOrder is Prism ParametersNode / BlockParametersNode child order
// in the declaration (source) sequence. Map iteration over kids is random, so
// collectParams must follow this list instead of childKeys' alphabetical order.
var paramChildOrder = []string{
	"requireds",
	"optionals",
	"rest",
	"posts",
	"keywords",
	"keyword_rest",
	"block",
	"parameters", // block_parameters_node wraps a parameters_node
}

func (b *builder) collectParams(n *pnode, fn *pb.StmtFunction) {
	if n == nil {
		return
	}
	if n.Name != "" && strings.HasSuffix(n.T, "parameter_node") && n.T != "parameters_node" && n.T != "block_parameters_node" && n.T != "it_parameters_node" {
		fn.Parameters = append(fn.Parameters, &pb.StmtParameter{Name: n.Name})
	}
	for _, key := range paramChildOrder {
		for _, child := range n.list(key) {
			b.collectParams(child, fn)
		}
	}
	for _, key := range childKeys(n, paramChildOrder...) {
		for _, child := range n.list(key) {
			b.collectParams(child, fn)
		}
	}
}

func (b *builder) target() *pb.Stmts {
	if b.fn != nil {
		return b.fn.Stmts
	}
	if class := b.curClass(); class != nil {
		return class.Stmts
	}
	if ns := b.curNamespace(); ns != nil {
		return ns.Stmts
	}
	return b.file.Stmts
}

func (b *builder) curClass() *pb.StmtClass {
	if len(b.classes) == 0 {
		return nil
	}
	return b.classes[len(b.classes)-1]
}

func (b *builder) curNamespace() *pb.StmtNamespace {
	if len(b.namespaces) == 0 {
		return nil
	}
	return b.namespaces[len(b.namespaces)-1]
}

func (b *builder) attachFunction(fn, outerFn *pb.StmtFunction, outerClass *pb.StmtClass, outerNs *pb.StmtNamespace) {
	if outerFn != nil {
		outerFn.Stmts.StmtFunction = append(outerFn.Stmts.StmtFunction, fn)
		return
	}
	if outerClass != nil {
		outerClass.Stmts.StmtFunction = append(outerClass.Stmts.StmtFunction, fn)
		return
	}
	if outerNs != nil {
		outerNs.Stmts.StmtFunction = append(outerNs.Stmts.StmtFunction, fn)
		return
	}
	b.file.Stmts.StmtFunction = append(b.file.Stmts.StmtFunction, fn)
}

func (b *builder) attachClass(class, outer *pb.StmtClass) {
	// A nested class stays on its parent. The file total walks that parent,
	// so listing the nested class on the file as well would count it twice.
	// Treesitter's Visitor.attachClass does the same.
	if ns := b.curNamespace(); ns != nil {
		ns.Stmts.StmtClass = append(ns.Stmts.StmtClass, class)
	}
	if outer != nil {
		outer.Stmts.StmtClass = append(outer.Stmts.StmtClass, class)
		return
	}
	b.file.Stmts.StmtClass = append(b.file.Stmts.StmtClass, class)
}

func (b *builder) attachNamespace(ns *pb.StmtNamespace) {
	if outer := b.curNamespace(); outer != nil {
		outer.Stmts.StmtNamespace = append(outer.Stmts.StmtNamespace, ns)
		return
	}
	b.file.Stmts.StmtNamespace = append(b.file.Stmts.StmtNamespace, ns)
}

func (b *builder) addIf(n *pnode) {
	b.target().StmtDecisionIf = append(b.target().StmtDecisionIf, &pb.StmtDecisionIf{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
}

func (b *builder) addElseIf(n *pnode) {
	b.target().StmtDecisionElseIf = append(b.target().StmtDecisionElseIf, &pb.StmtDecisionElseIf{
		Stmts:    engine.FactoryStmts(),
		Location: locationOf(n),
	})
}

func (b *builder) enclosingScope() string {
	if class := b.curClass(); class != nil && class.Name != nil {
		return class.Name.Qualified
	}
	if ns := b.curNamespace(); ns != nil && ns.Name != nil {
		return ns.Name.Qualified
	}
	return ""
}

func (b *builder) addDep(namespace, name string) {
	if name == "" {
		return
	}
	from := b.enclosingScope()
	dep := &pb.StmtExternalDependency{Namespace: namespace, ClassName: name, From: from}
	b.file.Stmts.StmtExternalDependencies = append(b.file.Stmts.StmtExternalDependencies, dep)
	if class := b.curClass(); class != nil {
		class.Stmts.StmtExternalDependencies = append(class.Stmts.StmtExternalDependencies, dep)
	} else if ns := b.curNamespace(); ns != nil {
		ns.Stmts.StmtExternalDependencies = append(ns.Stmts.StmtExternalDependencies, dep)
	}
}

// Require kinds are stored on StmtExternalDependency.FunctionName. ClassName
// stays empty so namesAFile treats them like a C++ #include: a file edge, not
// a package node. From stays empty for the same reason C++ leaves includes
// without a scope.
const (
	requireKind         = "require"
	requireRelativeKind = "require_relative"
)

func (b *builder) addRequire(kind, spec string) {
	b.file.Stmts.StmtExternalDependencies = append(b.file.Stmts.StmtExternalDependencies, &pb.StmtExternalDependency{
		Namespace:    spec,
		FunctionName: kind,
	})
}

func (b *builder) op(name string) {
	if b.fn == nil || name == "" {
		return
	}
	b.fn.Operators = append(b.fn.Operators, &pb.StmtOperator{Name: name})
}

// recordCommas counts commas that separate parameters or arguments. Commas
// inside a string, heredoc, or symbol are part of the literal, and a nested
// list owns the commas in its own span.
func (b *builder) recordCommas(n *pnode) {
	if n == nil || n.SB < 0 || n.EB > len(b.src) || n.SB >= n.EB {
		return
	}
	skips := commaSkips(n)
	for i := n.SB; i < n.EB; i++ {
		if b.src[i] != ',' || spanCovers(skips, i) {
			continue
		}
		b.op(",")
	}
}

func commaSkips(n *pnode) [][2]int {
	var spans [][2]int
	var walk func(*pnode)
	walk = func(node *pnode) {
		if node == nil {
			return
		}
		for _, kids := range node.kids {
			for _, child := range kids {
				if child == nil {
					continue
				}
				if skipsCommaSpan(child.T) {
					if child.SB < child.EB {
						spans = append(spans, [2]int{child.SB, child.EB})
					}
					continue
				}
				walk(child)
			}
		}
	}
	walk(n)
	return spans
}

func skipsCommaSpan(nodeType string) bool {
	switch nodeType {
	case "string_node", "interpolated_string_node",
		"x_string_node", "interpolated_x_string_node",
		"symbol_node", "interpolated_symbol_node",
		"parameters_node", "arguments_node":
		return true
	default:
		return false
	}
}

func spanCovers(spans [][2]int, offset int) bool {
	for _, span := range spans {
		if offset >= span[0] && offset < span[1] {
			return true
		}
	}
	return false
}

func (b *builder) operand(name string) {
	if b.fn == nil || name == "" {
		return
	}
	b.fn.Operands = append(b.fn.Operands, &pb.StmtOperand{Name: name})
}

func (b *builder) mark(n *pnode) {
	if n == nil || n.SL < 1 || n.SL >= len(b.marks) {
		return
	}
	b.marks[n.SL] = true
}

func (b *builder) countMarks(start, end int) int32 {
	if start < 1 {
		start = 1
	}
	var count int32
	for line := start; line <= end && line < len(b.marks); line++ {
		if b.marks[line] {
			count++
		}
	}
	return count
}

// countOwnedMarks counts statement lines of n, excluding functions and classes
// declared inside it. Those scopes own their own lines.
func (b *builder) countOwnedMarks(n *pnode) int32 {
	if n == nil {
		return 0
	}
	total := b.countMarks(n.SL, n.EL)
	var walk func(*pnode, bool)
	walk = func(node *pnode, top bool) {
		if node == nil {
			return
		}
		if !top && (node.T == "def_node" || node.T == "class_node" || node.T == "module_node") {
			total -= b.countMarks(node.SL, node.EL)
			return
		}
		for _, key := range childKeys(node) {
			for _, child := range node.list(key) {
				walk(child, false)
			}
		}
	}
	walk(n, true)
	if total < 0 {
		return 0
	}
	return total
}

func locationOf(n *pnode) *pb.StmtLocationInFile {
	if n == nil {
		return nil
	}
	return &pb.StmtLocationInFile{
		StartLine:    int32(n.SL),
		EndLine:      int32(n.EL),
		StartFilePos: int32(n.SB),
		EndFilePos:   int32(n.EB),
	}
}
