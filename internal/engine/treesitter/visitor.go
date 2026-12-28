package treesitter

import (
	"path/filepath"
	"strings"
	"sync/atomic"

	engine "github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

type Visitor struct {
	// CognitiveSteps is optional. Supplying an empty map collects the location
	// and cost of each decision without keeping the tree or the source alive.
	CognitiveSteps map[*pb.StmtFunction][]CognitiveStep
	// structureOnly is StructureOnly as it was when the visit began.
	structureOnly  bool
	requireMetrics bool
	ad             LangAdapter
	file           *pb.File
	ns             *pb.StmtNamespace
	lines          []string
	// joined is the source rebuilt from lines. The adapters that extract
	// operators, operands or method calls from the source text are called once
	// per scope and all need it, so it is built once: building it per scope
	// would copy the whole file for every function it holds.
	joined []byte
	// src is the source as parsed, the one the positions of the nodes refer to.
	src []byte

	classStk []*pb.StmtClass
	funcStk  []*pb.StmtFunction

	// receiverMethods holds the methods declared outside of the class they
	// belong to (Go receivers). They are attached to their class once the whole
	// file has been visited, because a method may be declared before its type.
	receiverMethods []receiverMethod
	// interfaceName is the qualified name of the interface being visited, so
	// that its methods are named after it the way a class names its own
	interfaceName string

	// logicalLines tells, for each line of the file, whether a statement starts
	// on it. LLOC at every level (file, class, function) is the number of such
	// lines in the scope's range, read from llocTotals.
	logicalLines []bool
	// llocTotals holds the running total of logical lines, so that the count
	// over a scope is a subtraction instead of a walk over the whole file.
	llocTotals []int32
	// lineIndex holds LOC, CLOC and NCLOC per line, scanned once for the file.
	lineIndex *engine.LineIndex
	// collected tells that the file-wide passes have run: they belong to the
	// first Visit call, the one receiving the root node.
	collected bool
}

// receiverMethod is a method waiting to be attached to the class of its
// receiver.
type receiverMethod struct {
	fn       *pb.StmtFunction
	receiver string
	// node is the declaration of the method, searched for the imports it uses
	// once the class is known.
	node *sitter.Node
}

// collectLogicalLines walks the whole tree once and records the lines on which
// a statement starts, following the model documented in statement.go.
//
// inClass and inFunction track the nearest enclosing scope, which is what
// tells a local declaration from a member one and a real statement from a
// field initializer.
func (v *Visitor) collectLogicalLines(node *sitter.Node) {
	var walk func(n *sitter.Node, inClass, inFunction bool)
	walk = func(n *sitter.Node, inClass, inFunction bool) {
		if n == nil {
			return
		}
		counts := false
		switch v.ad.Statement(n) {
		case IsStatement:
			// a statement written directly in a class body initializes a
			// member; it is not an instruction of the program
			counts = !inClass
		case IsLocalDeclaration:
			counts = inFunction
		}
		if counts {
			if line := int(n.StartPosition().Row); line < len(v.logicalLines) {
				v.logicalLines[line] = true
			}
		}

		childInClass, childInFunction := inClass, inFunction
		switch {
		case v.ad.IsFunction(n):
			childInClass, childInFunction = false, true
		case v.ad.IsClass(n):
			childInClass, childInFunction = true, false
		default:
			if ia, ok := v.ad.(InterfaceAware); ok && ia.IsInterface(n) {
				childInClass, childInFunction = true, false
			}
		}
		for i := uint(0); i < n.ChildCount(); i++ {
			walk(n.Child(i), childInClass, childInFunction)
		}
	}
	walk(node, false, false)
}

// countLogicalLines returns the number of logical lines within the 1-based
// inclusive line range.
func (v *Visitor) countLogicalLines(start, end int) int {
	if len(v.llocTotals) == 0 {
		return 0
	}
	if start < 1 {
		start = 1
	}
	if end > len(v.logicalLines) {
		end = len(v.logicalLines)
	}
	if end < start {
		return 0
	}
	return int(v.llocTotals[end] - v.llocTotals[start-1])
}

// indexLogicalLines turns the lines carrying a statement into running totals,
// once the whole tree has been walked.
func (v *Visitor) indexLogicalLines() {
	v.llocTotals = make([]int32, len(v.logicalLines)+1)
	for i, carries := range v.logicalLines {
		total := v.llocTotals[i]
		if carries {
			total++
		}
		v.llocTotals[i+1] = total
	}
}

// locationOf converts a tree-sitter node position into a 1-based file
// location. Downstream consumers (rules, review, SARIF) rely on it to anchor
// findings to the exact line.
func locationOf(node *sitter.Node) *pb.StmtLocationInFile {
	if node == nil {
		return nil
	}
	return &pb.StmtLocationInFile{
		StartLine:    int32(node.StartPosition().Row) + 1,
		EndLine:      int32(node.EndPosition().Row) + 1,
		StartFilePos: int32(node.StartByte()),
		EndFilePos:   int32(node.EndByte()),
	}
}

func (v *Visitor) curStmts() *pb.Stmts {
	if f := v.curFunc(); f != nil {
		return f.Stmts
	}
	if c := v.curClass(); c != nil {
		return c.Stmts
	}
	return v.file.Stmts
}

// StructureOnly makes the visitors skip what only the metrics need:
// decisions, cognitive complexity, logical lines, operators and operands.
// What is left is what a dependency graph is read from: namespaces,
// classes, functions and their imports. Reading a tree that way is several
// times faster. It is a switch for a whole parse, not for one file.
var StructureOnly atomic.Bool

func NewVisitor(ad LangAdapter, path string, src []byte) *Visitor {
	lines := engine.SplitSourceLines(src)
	mod := ad.ModuleNameFromPath(filepath.Base(path))

	v := &Visitor{
		ad:     ad,
		file:   &pb.File{Path: path, ProgrammingLanguage: "", Stmts: engine.FactoryStmts(), LinesOfCode: &pb.LinesOfCode{LinesOfCode: int32(len(lines))}},
		ns:     &pb.StmtNamespace{Name: &pb.Name{Short: mod, Qualified: mod}, Stmts: engine.FactoryStmts(), LinesOfCode: &pb.LinesOfCode{}},
		lines:  lines,
		joined: []byte(strings.Join(lines, "\n")),
		src:    src,
	}
	v.lineIndex = engine.NewLineIndex(lines, v.commentSyntax())

	return v
}

// commentSyntax returns the comment syntax declared by the adapter, or a
// permissive default when it declares none.
func (v *Visitor) commentSyntax() engine.CommentSyntax {
	if cs, ok := v.ad.(interface{ CommentSyntax() engine.CommentSyntax }); ok {
		return cs.CommentSyntax()
	}
	return engine.DefaultCommentSyntax()
}

// linesOfCodeIn measures the 1-based inclusive line range of a scope: its
// physical size, how many of those lines are comments, how many hold code, and
// how many carry a statement.
func (v *Visitor) linesOfCodeIn(start, end int) *pb.LinesOfCode {
	loc := v.lineIndex.Count(start, end)
	loc.LogicalLinesOfCode = int32(v.countLogicalLines(start, end))
	return loc
}

func (v *Visitor) Result() *pb.File {
	// methods declared outside of their class (Go receivers) are attached now
	// that every class of the file is known
	v.bindReceiverMethods()

	if len(v.file.Stmts.StmtNamespace) == 0 {
		v.file.Stmts.StmtNamespace = append(v.file.Stmts.StmtNamespace, v.ns)
	}

	v.file.LinesOfCode = v.linesOfCodeIn(1, len(v.lines))

	return v.file
}

func (v *Visitor) pushClass(c *pb.StmtClass) {
	v.classStk = append(v.classStk, c)
}

func (v *Visitor) popClass() {
	v.classStk = v.classStk[:len(v.classStk)-1]
}

func (v *Visitor) curClass() *pb.StmtClass {
	if len(v.classStk) == 0 {
		return nil
	}
	return v.classStk[len(v.classStk)-1]
}

func (v *Visitor) pushFunc(f *pb.StmtFunction) {
	v.funcStk = append(v.funcStk, f)
}

func (v *Visitor) popFunc() {
	v.funcStk = v.funcStk[:len(v.funcStk)-1]
}

func (v *Visitor) curFunc() *pb.StmtFunction {
	if len(v.funcStk) == 0 {
		return nil
	}
	return v.funcStk[len(v.funcStk)-1]
}

func (v *Visitor) attachClass(c *pb.StmtClass) {
	v.ns.Stmts.StmtClass = append(v.ns.Stmts.StmtClass, c)
	if f := v.curFunc(); f != nil {
		f.Stmts.StmtClass = append(f.Stmts.StmtClass, c)
		return
	}
	if pc := v.curClass(); pc != nil {
		pc.Stmts.StmtClass = append(pc.Stmts.StmtClass, c)
		return
	}
	v.file.Stmts.StmtClass = append(v.file.Stmts.StmtClass, c)
}

func (v *Visitor) attachFunction(fn *pb.StmtFunction) {
	v.ns.Stmts.StmtFunction = append(v.ns.Stmts.StmtFunction, fn)
	if f := v.curFunc(); f != nil {
		f.Stmts.StmtFunction = append(f.Stmts.StmtFunction, fn)
		return
	}
	if pc := v.curClass(); pc != nil {
		pc.Stmts.StmtFunction = append(pc.Stmts.StmtFunction, fn)
		return
	}
	v.file.Stmts.StmtFunction = append(v.file.Stmts.StmtFunction, fn)
}

// Optional interface support
// An adapter can implement this to let Visitor create StmtInterface nodes.
type InterfaceAware interface {
	IsInterface(*sitter.Node) bool
}

// InheritanceAware lets an adapter report the types a class declaration
// extends from the node itself (a superclass clause, a base class list).
type InheritanceAware interface {
	Superclasses(*sitter.Node) []*pb.Name
}

// QualifiedNameAware lets an adapter compute the short and qualified names of
// a class or a function from the node itself, including any enclosing scope
// the generic traversal cannot know about (C++ namespace blocks, which are
// per-declaration rather than per-file). When the adapter implements it and
// answers a non-empty short name, that answer takes precedence over the
// generic NodeName + file-namespace prefixing.
type QualifiedNameAware interface {
	NodeQualifiedName(n *sitter.Node) (short, qualified string)
}

// ReceiverAware lets an adapter tell that a function node is a method bound to a
// type declared elsewhere in the file. Go declares its methods at the top level,
// outside of the struct they belong to: without this, a struct would hold no
// method at all and every class-level metric (cohesion, number of methods)
// would ignore them.
type ReceiverAware interface {
	// ReceiverTypeName returns the short name of the type the method is bound
	// to, or an empty string when the node is a plain function.
	ReceiverTypeName(*sitter.Node) string
}

// bindReceiverMethods moves the methods declared with a receiver into the class
// of that receiver. The method is moved and not copied, so that it stays
// reachable exactly once from the file.
func (v *Visitor) bindReceiverMethods() {
	if len(v.receiverMethods) == 0 {
		return
	}

	classes := map[string]*pb.StmtClass{}
	for _, c := range v.ns.Stmts.StmtClass {
		if c != nil && c.Name != nil {
			classes[c.Name.Short] = c
		}
	}

	for _, rm := range v.receiverMethods {
		class, ok := classes[rm.receiver]
		if !ok {
			// the receiver type is declared in another file of the package: the
			// method stays where it is
			continue
		}
		if class.Stmts == nil {
			class.Stmts = engine.FactoryStmts()
		}
		class.Stmts.StmtFunction = append(class.Stmts.StmtFunction, rm.fn)
		v.file.Stmts.StmtFunction = removeFunction(v.file.Stmts.StmtFunction, rm.fn)
		if rm.fn.Name != nil {
			// qualify with the receiver: two structs of the same file may
			// declare a method with the same name
			rm.fn.Name.Qualified = v.ad.AttachQualified(class.Name.Qualified, rm.fn.Name.Short)
		}
		addLinesOfCode(class.LinesOfCode, rm.fn.LinesOfCode)
		// what the method uses, the class uses
		v.attachImportsUsedBy(class, rm.node)
	}
	v.receiverMethods = nil
}

// addLinesOfCode adds the size of a method declared outside of the body of its
// type to the size of that type.
//
// Go and Rust declare methods next to the type rather than inside it, so the
// declaration span of the type covers its fields only. Without this, a struct
// with two hundred lines of methods would report the three lines of its field
// list, and would look like the smallest type of the file while being the
// largest.
func addLinesOfCode(dst, src *pb.LinesOfCode) {
	if dst == nil || src == nil {
		return
	}
	dst.LinesOfCode += src.LinesOfCode
	dst.LogicalLinesOfCode += src.LogicalLinesOfCode
	dst.CommentLinesOfCode += src.CommentLinesOfCode
	dst.NonCommentLinesOfCode += src.NonCommentLinesOfCode
}

func removeFunction(list []*pb.StmtFunction, fn *pb.StmtFunction) []*pb.StmtFunction {
	for i, item := range list {
		if item == fn {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}

// namespaceSeparator returns the separator used between a namespace and a
// class name in qualified names. Defaults to "\\" (PHP-style); adapters can
// implement NamespaceSeparator() to override (e.g. "." for Java/C#).
func (v *Visitor) namespaceSeparator() string {
	if s, ok := v.ad.(interface{ NamespaceSeparator() string }); ok {
		return s.NamespaceSeparator()
	}
	return "\\"
}

// prepareFile runs once on the root before descending. A script can
// branch outside functions, so decision counts need the entire file.
func (v *Visitor) prepareFile(node *sitter.Node) {
	v.collected = true
	// A recovered tree can still contain useful declarations. Keep it,
	// but let review skip metric comparisons for this incomplete file.
	if node.HasError() {
		v.file.Errors = append(v.file.Errors, "Parse error")
	}
	// Some languages put unit tests in production files. Inspect the
	// root while the tree is live so the result can be cached by content.
	if classifier, ok := v.ad.(interface{ IsTestSource(*sitter.Node) bool }); ok {
		v.file.IsTest = classifier.IsTestSource(node)
	}
	v.logicalLines = make([]bool, len(v.lines))
	v.structureOnly = !v.requireMetrics && StructureOnly.Load()
	if !v.structureOnly {
		v.collectLogicalLines(node)
		v.indexLogicalLines()
		v.collectDecisions(node, v.file.Stmts)
	}
}

// VisitWithMetrics requests scores on a fresh visitor even if a concurrent
// graph scan has enabled structure-only parsing. It never mutates global state.
func (v *Visitor) VisitWithMetrics(root *sitter.Node) {
	v.requireMetrics = true
	v.Visit(root)
}

func (v *Visitor) Visit(node *sitter.Node) {
	if !v.collected {
		v.prepareFile(node)
	}

	switch {
	case v.ad.IsModule(node):
		for i := uint(0); i < node.ChildCount(); i++ {
			v.Visit(node.Child(i))
		}
		return
	case func() bool {
		if ia, ok := v.ad.(InterfaceAware); ok {
			return ia.IsInterface(node)
		}
		return false
	}():
		name := v.ad.NodeName(node)
		qualified := name
		if v.ns != nil && v.ns.Name != nil {
			ns := v.ns.Name.Qualified
			if ns != "" {
				qualified = ns + v.namespaceSeparator() + name
			}
		}
		itf := &pb.StmtInterface{
			Name:     &pb.Name{Short: name, Qualified: qualified},
			Stmts:    engine.FactoryStmts(),
			Location: locationOf(node),
		}
		body := v.ad.NodeBody(node)
		// attach to namespace and file
		v.ns.Stmts.StmtInterface = append(v.ns.Stmts.StmtInterface, itf)
		v.file.Stmts.StmtInterface = append(v.file.Stmts.StmtInterface, itf)
		// what the interface extends, on behalf of the interface
		v.recordImportsFrom(node, qualified)
		// visit body
		previous := v.interfaceName
		v.interfaceName = qualified
		v.ad.EachChildBody(body, func(ch *sitter.Node) { v.Visit(ch) })
		v.interfaceName = previous
		return

	case v.ad.IsClass(node):
		name := v.ad.NodeName(node)
		qualified := name
		// qualify with namespace if provided (PHP namespaces, even single segment)
		if qn, ok := v.ad.(QualifiedNameAware); ok {
			if short, q := qn.NodeQualifiedName(node); short != "" {
				name, qualified = short, q
			}
		} else if v.ns != nil && v.ns.Name != nil {
			ns := v.ns.Name.Qualified
			if ns != "" {
				qualified = ns + v.namespaceSeparator() + name
			}
		}
		c := &pb.StmtClass{
			Name:        &pb.Name{Short: name, Qualified: qualified},
			Stmts:       engine.FactoryStmts(),
			LinesOfCode: &pb.LinesOfCode{},
			Location:    locationOf(node),
		}
		body := v.ad.NodeBody(node)
		// A scope is as long as its declaration: from the line the class opens
		// on to the line it closes on, inclusive. Measuring the body instead
		// would drop the signature line whenever the opening brace sits on a
		// line of its own, so the very same class would shrink by one line when
		// reformatted.
		start, end := int(node.StartPosition().Row)+1, int(node.EndPosition().Row)+1
		c.LinesOfCode = v.linesOfCodeIn(start, end)

		// Pre-initialize class-level CLOC from class body to preserve expected semantics in tests
		if c.Stmts == nil {
			c.Stmts = engine.FactoryStmts()
		}
		if c.Stmts.Analyze == nil {
			c.Stmts.Analyze = &pb.Analyze{}
		}
		if c.Stmts.Analyze.Volume == nil {
			c.Stmts.Analyze.Volume = &pb.Volume{}
		}
		cl := c.LinesOfCode.CommentLinesOfCode
		c.Stmts.Analyze.Volume.Cloc = &cl

		if ia, ok := v.ad.(InheritanceAware); ok {
			c.Extends = ia.Superclasses(node)
		}
		v.attachClass(c)
		// the dependencies written on the declaration itself: what the class
		// extends and implements, its attributes
		v.pushClass(c)
		v.recordImports(node, false)
		v.popClass()
		// If adapter can list direct class operands (e.g., PHP properties), attach them
		if va, ok := v.ad.(interface{ ClassDirectOperands(*sitter.Node) []string }); ok {
			for _, p := range va.ClassDirectOperands(node) {
				c.Operands = append(c.Operands, &pb.StmtOperand{Name: p})
			}
		}

		// decisions written directly in the class body (field initializers,
		// static blocks) belong to the class, not to any of its methods
		if !v.structureOnly {
			v.collectDecisions(node, c.Stmts)
		}

		v.pushClass(c)
		v.ad.EachChildBody(body, func(ch *sitter.Node) { v.Visit(ch) })
		v.attachImportsUsedBy(c, node)
		v.popClass()
		return

	case v.ad.IsFunction(node):
		name := v.ad.NodeName(node)
		qualified := name
		if qn, ok := v.ad.(QualifiedNameAware); ok {
			if short, q := qn.NodeQualifiedName(node); short != "" {
				name, qualified = short, q
			}
		} else if cls := v.curClass(); cls != nil {
			qualified = v.ad.AttachQualified(cls.Name.Qualified, name)
		} else if v.interfaceName != "" {
			qualified = v.ad.AttachQualified(v.interfaceName, name)
		}

		fn := &pb.StmtFunction{
			Name:        &pb.Name{Short: name, Qualified: qualified},
			Stmts:       engine.FactoryStmts(),
			LinesOfCode: &pb.LinesOfCode{},
			Location:    locationOf(node),
		}
		if params := v.ad.NodeParams(node); params != nil {
			v.ad.EachParamIdent(params, func(id string) {
				fn.Parameters = append(fn.Parameters, &pb.StmtParameter{Name: id})
			})
		}
		body := v.ad.NodeBody(node)
		// as for a class: the declaration span, so that the signature line
		// counts in every language and under every brace style
		nodeStart := int(node.StartPosition().Row) + 1
		nodeEnd := int(node.EndPosition().Row) + 1
		fn.LinesOfCode = v.linesOfCodeIn(nodeStart, nodeEnd)
		if !v.structureOnly {
			cognitive := v.cognitiveComplexity(node, fn)
			fn.CognitiveComplexity = &cognitive
		}

		v.attachFunction(fn)
		if ra, ok := v.ad.(ReceiverAware); ok && v.curClass() == nil {
			if receiver := ra.ReceiverTypeName(node); receiver != "" {
				v.receiverMethods = append(v.receiverMethods, receiverMethod{fn: fn, receiver: receiver, node: node})
			}
		}
		// the whole declaration is scanned, not only the body: a default
		// argument value can hold a ternary or a boolean operator
		if !v.structureOnly {
			v.collectDecisions(node, fn.Stmts)
		}

		v.pushFunc(fn)
		// the dependencies written on the signature: parameter and return
		// types, attributes
		v.recordImports(node, true)
		v.ad.EachChildBody(body, func(ch *sitter.Node) { v.Visit(ch) })
		// optional: extract operators/operands from source per adapter
		if va, ok := v.ad.(interface {
			ExtractOperatorsOperands(src []byte, startLine, endLine int) (ops []string, operands []string)
		}); ok && !v.structureOnly {
			ops, opr := va.ExtractOperatorsOperands(v.joined, nodeStart, nodeEnd)
			for _, o := range ops {
				fn.Operators = append(fn.Operators, &pb.StmtOperator{Name: o})
			}
			for _, p := range opr {
				fn.Operands = append(fn.Operands, &pb.StmtOperand{Name: p})
			}
		}
		fn.MethodCalls = v.methodCalls(body, nodeStart, nodeEnd)
		v.popFunc()
		return
	}

	// Imports and externals
	v.recordImports(node, true)

	// Fallback
	for i := uint(0); i < node.ChildCount(); i++ {
		v.Visit(node.Child(i))
	}
}

// isScopeBoundary reports whether a node opens a scope that owns its own
// decisions. collectDecisions stops there, so a method never inflates the
// class that declares it and a closure never inflates its enclosing function.
func (v *Visitor) isScopeBoundary(n *sitter.Node) bool {
	if n == nil {
		return false
	}
	if v.ad.IsClass(n) || v.ad.IsFunction(n) {
		return true
	}
	if ia, ok := v.ad.(InterfaceAware); ok && ia.IsInterface(n) {
		return true
	}
	return false
}

// collectDecisions records, on target, every decision point of the subtree
// rooted at scope, excluding the scopes nested inside it.
//
// It walks the whole subtree rather than following the structural traversal:
// a decision can hide anywhere, including in the condition of another decision
// (`if a && b`), in a case branch or in a default argument. Nodes are recorded
// flat, each with its location, because what a metric needs is how many
// branches a scope has and where they are, not how they nest.
func (v *Visitor) collectDecisions(scope *sitter.Node, target *pb.Stmts) {
	if scope == nil || target == nil {
		return
	}
	var walk func(n, parent *sitter.Node)
	walk = func(n, parent *sitter.Node) {
		if n == nil {
			return
		}
		v.recordDecision(n, parent, target)
		for i := uint(0); i < n.ChildCount(); i++ {
			if ch := n.Child(i); !v.isScopeBoundary(ch) {
				walk(ch, n)
			}
		}
	}
	// the scope node itself is not a decision: start at its children
	for i := uint(0); i < scope.ChildCount(); i++ {
		if ch := scope.Child(i); !v.isScopeBoundary(ch) {
			walk(ch, scope)
		}
	}
}

// decision classifies n, a child of parent. The parent is handed to the
// adapters that need it, which spares them asking the node for it: tree-sitter
// answers that by walking down from the root of the tree.
func (v *Visitor) decision(n, parent *sitter.Node) DecisionKind {
	if pd, ok := v.ad.(ParentDecider); ok {
		return pd.DecisionIn(n, parent)
	}
	return v.ad.Decision(n)
}

// decisionLocation returns the source range a decision covers.
//
// For an if, the else branch is cut out: `if a {} else if b {}` is a chain of
// sibling branches, not two nested ones, and a metric reading these ranges as
// nesting must not see a depth of two there.
func (v *Visitor) decisionLocation(n *sitter.Node, kind DecisionKind) *pb.StmtLocationInFile {
	loc := locationOf(n)
	if loc == nil || kind != DecIf {
		return loc
	}
	// grammars without an else node (Go, Java, C#) expose it as a field
	alt := n.ChildByFieldName("alternative")
	if alt == nil {
		// the others (PHP, TypeScript, Python, Rust) make it a child clause
		for i := uint(0); i < n.ChildCount() && alt == nil; i++ {
			switch v.decision(n.Child(i), n) {
			case DecElse, DecElif:
				alt = n.Child(i)
			}
		}
	}
	if alt == nil {
		return loc
	}
	loc.EndLine = int32(alt.StartPosition().Row) + 1
	loc.EndFilePos = int32(alt.StartByte())
	return loc
}

func (v *Visitor) recordDecision(n, parent *sitter.Node, target *pb.Stmts) {
	kind := v.decision(n, parent)
	loc := v.decisionLocation(n, kind)
	switch kind {
	case DecIf:
		target.StmtDecisionIf = append(target.StmtDecisionIf,
			&pb.StmtDecisionIf{Stmts: engine.FactoryStmts(), Location: loc})
	case DecElif:
		target.StmtDecisionElseIf = append(target.StmtDecisionElseIf,
			&pb.StmtDecisionElseIf{Stmts: engine.FactoryStmts(), Location: loc})
	case DecElse:
		target.StmtDecisionElse = append(target.StmtDecisionElse,
			&pb.StmtDecisionElse{Stmts: engine.FactoryStmts(), Location: loc})
	case DecLoop:
		target.StmtLoop = append(target.StmtLoop,
			&pb.StmtLoop{Stmts: engine.FactoryStmts(), Location: loc})
	case DecSwitch:
		target.StmtDecisionSwitch = append(target.StmtDecisionSwitch,
			&pb.StmtDecisionSwitch{Stmts: engine.FactoryStmts(), Location: loc})
	case DecCase:
		target.StmtDecisionCase = append(target.StmtDecisionCase,
			&pb.StmtDecisionCase{Stmts: engine.FactoryStmts(), Location: loc})
	case DecCatch:
		target.StmtDecisionCatch = append(target.StmtDecisionCatch,
			&pb.StmtDecisionCatch{Stmts: engine.FactoryStmts(), Location: loc})
	case DecTernary:
		target.StmtDecisionTernary = append(target.StmtDecisionTernary,
			&pb.StmtDecisionTernary{Stmts: engine.FactoryStmts(), Location: loc})
	case DecLogical:
		op := ""
		if lo, ok := v.ad.(interface {
			LogicalOperator(*sitter.Node) string
		}); ok {
			op = lo.LogicalOperator(n)
		}
		target.StmtDecisionLogical = append(target.StmtDecisionLogical,
			&pb.StmtDecisionLogical{Stmts: engine.FactoryStmts(), Location: loc, Operator: op})
	case DecDefault:
		// the fallback branch of a switch opens no new path
	}
}

// attachImportsUsedBy couples a class to the imports of its file that it
// names in its body.
//
// Most languages import at the top of the file and use from within the
// classes: the import says what the file depends on, and only the body says
// which class does. A class is therefore given every import of the file whose
// name is written somewhere in its declaration, so that its coupling is
// measured the same way as in a language whose imports sit inside the class.
// A nameless import, as a wildcard or a namespace-wide directive, cannot be
// looked for and stays on the file.
//
// The classes declared inside the class are left out of the search: they are
// coupled on their own, and what they use is not what the enclosing class uses.
// So is the text of a string: every grammar hands it out as a named leaf
// (string_content, string_fragment, interpreted_string_literal_content), and a
// "cpp" in a list of extensions does not use the import named cpp.
// recordImports asks the adapter for the dependencies written on a node and
// files them under the scope they are used from: the function, else the class,
// else the namespace. A dependency is written on the class it is used in, on
// the statements of the current scope when withScope is set, and on the
// namespace, so that every reader finds it where it looks.
func (v *Visitor) recordImports(node *sitter.Node, withScope bool) {
	items := v.ad.Imports(node)
	if len(items) == 0 {
		return
	}
	from := ""
	if f := v.curFunc(); f != nil && f.Name != nil {
		from = f.Name.Qualified
		if from == "" {
			from = f.Name.Short
		}
	} else if c := v.curClass(); c != nil && c.Name != nil {
		from = c.Name.Qualified
		if from == "" {
			from = c.Name.Short
		}
	} else if v.ns != nil && v.ns.Name != nil {
		from = v.ns.Name.Qualified
		if from == "" {
			from = v.ns.Name.Short
		}
	}
	class := v.curClass()
	var scope *pb.Stmts
	if withScope {
		scope = v.curStmts()
	}
	for _, it := range items {
		// A file-path import carries Form and no Name: Module is a path, not a type.
		if it.Form != "" && it.Name == "" {
			if v.file != nil && v.file.Stmts != nil {
				v.file.Stmts.StmtExternalDependencies = append(v.file.Stmts.StmtExternalDependencies, &pb.StmtExternalDependency{
					Namespace:    it.Module,
					FunctionName: it.Form,
				})
			}
			continue
		}
		dep := &pb.StmtExternalDependency{ClassName: it.Name, Namespace: it.Module, From: from}
		if class != nil {
			class.Stmts.StmtExternalDependencies = append(class.Stmts.StmtExternalDependencies, dep)
		}
		if scope != nil && (class == nil || scope != class.Stmts) {
			scope.StmtExternalDependencies = append(scope.StmtExternalDependencies, dep)
		}
		if class == nil && v.ns != nil && v.ns.Stmts != nil && (scope == nil || scope != v.ns.Stmts) {
			v.ns.Stmts.StmtExternalDependencies = append(v.ns.Stmts.StmtExternalDependencies, dep)
		}
	}
}

// recordImportsFrom files the dependencies written on a node under a scope
// named explicitly, the way an interface declaration is: the interface is not
// a class the visitor keeps on its stack.
func (v *Visitor) recordImportsFrom(node *sitter.Node, from string) {
	items := v.ad.Imports(node)
	if len(items) == 0 || v.ns == nil || v.ns.Stmts == nil {
		return
	}
	for _, it := range items {
		v.ns.Stmts.StmtExternalDependencies = append(v.ns.Stmts.StmtExternalDependencies, &pb.StmtExternalDependency{ClassName: it.Name, Namespace: it.Module, From: from})
	}
}

func (v *Visitor) attachImportsUsedBy(c *pb.StmtClass, node *sitter.Node) {
	if c == nil || c.Stmts == nil || v.ns == nil || v.ns.Stmts == nil || v.src == nil {
		return
	}
	fileScope := ""
	if v.ns.Name != nil {
		fileScope = v.ns.Name.Qualified
	}
	imports := make([]*pb.StmtExternalDependency, 0)
	for _, dep := range v.ns.Stmts.StmtExternalDependencies {
		if dep != nil && dep.ClassName != "" && dep.From == fileScope {
			imports = append(imports, dep)
		}
	}
	if len(imports) == 0 {
		return
	}

	wanted := make(map[string]struct{}, len(imports))
	for _, dep := range imports {
		wanted[dep.ClassName] = struct{}{}
	}
	named := make(map[string]struct{})
	var walk func(n *sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		if !SameNode(n, node) && v.ad.IsClass(n) {
			return
		}
		if n.ChildCount() == 0 {
			if !n.IsNamed() {
				return
			}
			// the kind is only asked of a leaf spelling an import, which few do
			text := n.Utf8Text(v.src)
			if _, ok := wanted[text]; ok && !strings.Contains(n.Kind(), "string") {
				named[text] = struct{}{}
			}
			return
		}
		for i := uint(0); i < n.ChildCount(); i++ {
			walk(n.Child(i))
		}
	}
	walk(node)

	already := make(map[string]struct{}, len(c.Stmts.StmtExternalDependencies))
	for _, dep := range c.Stmts.StmtExternalDependencies {
		if dep != nil {
			already[dep.Namespace+"|"+dep.ClassName] = struct{}{}
		}
	}
	from := ""
	if c.Name != nil {
		from = c.Name.Qualified
		if from == "" {
			from = c.Name.Short
		}
	}
	for _, dep := range imports {
		key := dep.Namespace + "|" + dep.ClassName
		if _, used := named[dep.ClassName]; !used {
			continue
		}
		if _, done := already[key]; done {
			continue
		}
		already[key] = struct{}{}
		c.Stmts.StmtExternalDependencies = append(c.Stmts.StmtExternalDependencies, &pb.StmtExternalDependency{
			ClassName:    dep.ClassName,
			FunctionName: dep.FunctionName,
			Namespace:    dep.Namespace,
			From:         from,
		})
	}
}
