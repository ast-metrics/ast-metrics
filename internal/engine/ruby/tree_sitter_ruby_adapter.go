package ruby

import (
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	Treesitter "github.com/ast-metrics/ast-metrics/internal/engine/treesitter"
	pb "github.com/ast-metrics/ast-metrics/pb"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

type TreeSitterAdapter struct {
	src  []byte
	root *sitter.Node
	own  Treesitter.OwnedTree
}

func NewTreeSitterAdapter(src []byte) *TreeSitterAdapter { return &TreeSitterAdapter{src: src} }

func (a *TreeSitterAdapter) SetSource(src []byte) {
	a.own.Release()
	a.src, a.root = src, nil
}
func (a *TreeSitterAdapter) SetRootNode(root *sitter.Node) { a.root = root }
func (a *TreeSitterAdapter) Language() *sitter.Language    { return grammar() }
func (a *TreeSitterAdapter) NamespaceSeparator() string    { return "::" }

// ensureRoot returns the tree shared by the runner, parsing the source when
// the adapter is used on its own (tests).
func (a *TreeSitterAdapter) ensureRoot(src []byte) (*sitter.Node, []byte) {
	source := a.src
	if source == nil {
		source = src
	}
	if a.root != nil {
		return a.root, source
	}
	if source == nil {
		return nil, nil
	}
	a.root = a.own.Root(a, source)
	return a.root, source
}

// These questions are asked on every node of every walk, so they are answered
// by symbol id rather than by node type name. See
// internal/engine/treesitter/symbols.go.
var (
	rubyModules   = &Treesitter.TypeSet{Language: grammar, Types: []string{"program"}}
	rubyClasses   = &Treesitter.TypeSet{Language: grammar, Types: []string{"class"}}
	rubyFunctions = &Treesitter.TypeSet{Language: grammar, Types: []string{"method", "singleton_method"}}
)

func (a *TreeSitterAdapter) IsModule(n *sitter.Node) bool { return rubyModules.Has(n) }
func (a *TreeSitterAdapter) IsClass(n *sitter.Node) bool {
	// Keyword tokens share Kind() "class" with the named class node.
	return n != nil && n.IsNamed() && rubyClasses.Has(n)
}
func (a *TreeSitterAdapter) IsFunction(n *sitter.Node) bool {
	return rubyFunctions.Has(n) || a.isDefineMethodCall(n)
}

// isDefineMethodCall reports whether n is a `define_method` / `define_singleton_method`
// call that carries a block. Ruby defines a method at runtime from that block, so the
// block is a method of its own and is treated as a function (as RuboCop's `dynamic`).
func (a *TreeSitterAdapter) isDefineMethodCall(n *sitter.Node) bool {
	if n == nil || n.Kind() != "call" {
		return false
	}
	m := n.ChildByFieldName("method")
	if m == nil {
		return false
	}
	switch a.text(m) {
	case "define_method", "define_singleton_method":
	default:
		return false
	}
	return a.defineMethodBlock(n) != nil
}

// defineMethodBlock returns the block that carries a define_method body. The
// method may be defined with a trailing block or with a lambda-like second
// argument: `-> {}`, `lambda {}`, `proc {}` or `Proc.new {}`.
func (a *TreeSitterAdapter) defineMethodBlock(n *sitter.Node) *sitter.Node {
	if blk := a.blockChild(n); blk != nil {
		return blk
	}
	arg := a.argument(n, 1)
	if arg == nil {
		return nil
	}
	if arg.Kind() == "lambda" {
		return arg.ChildByFieldName("body")
	}
	if arg.Kind() == "call" && a.isLambdaLikeCall(arg) {
		return a.blockChild(arg)
	}
	return nil
}

// isLambdaLikeCall reports whether n is a bare `lambda` / `proc` call or
// `Proc.new`, which turn their block into a callable object.
func (a *TreeSitterAdapter) isLambdaLikeCall(n *sitter.Node) bool {
	m := n.ChildByFieldName("method")
	if m == nil {
		return false
	}
	switch a.text(m) {
	case "lambda", "proc":
		if r := n.ChildByFieldName("receiver"); r != nil && a.text(r) != "Kernel" {
			return false
		}
		return true
	case "new":
		r := n.ChildByFieldName("receiver")
		return r != nil && a.text(r) == "Proc"
	}
	return false
}

// argument returns the nth named argument of a call, or nil.
func (a *TreeSitterAdapter) argument(n *sitter.Node, i int) *sitter.Node {
	args := n.ChildByFieldName("arguments")
	if args == nil || i < 0 || i >= int(args.NamedChildCount()) {
		return nil
	}
	return args.NamedChild(uint(i))
}

// blockChild returns the `block` / `do_block` child of a call node.
func (a *TreeSitterAdapter) blockChild(n *sitter.Node) *sitter.Node {
	if blk := n.ChildByFieldName("block"); blk != nil {
		return blk
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		if k := n.Child(i).Kind(); k == "block" || k == "do_block" {
			return n.Child(i)
		}
	}
	return nil
}

// defineMethodName reads the method name from the first argument of a define_method
// call: `:foo` -> "foo", `"foo"` -> "foo", falling back to "dynamic".
func (a *TreeSitterAdapter) defineMethodName(n *sitter.Node) string {
	args := n.ChildByFieldName("arguments")
	if args != nil {
		for i := uint(0); i < args.NamedChildCount(); i++ {
			arg := args.NamedChild(i)
			if arg == nil {
				continue
			}
			switch arg.Kind() {
			case "simple_symbol", "symbol":
				if s := strings.TrimPrefix(a.text(arg), ":"); s != "" {
					return s
				}
			case "string":
				if s := a.stringValue(arg); s != "" {
					return s
				}
			}
		}
	}
	return "dynamic"
}

func (a *TreeSitterAdapter) text(n *sitter.Node) string {
	if n == nil || a.src == nil {
		return ""
	}
	return string(a.src[n.StartByte():n.EndByte()])
}

func (a *TreeSitterAdapter) NodeName(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	if a.isDefineMethodCall(n) {
		return a.defineMethodName(n)
	}
	if name := n.ChildByFieldName("name"); name != nil {
		return a.constLeaf(name)
	}
	return ""
}

// constLeaf reads the rightmost constant or identifier of a name: "Foo" from
// `A::B::Foo`, or the operator of `def <=>`.
func (a *TreeSitterAdapter) constLeaf(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "constant", "identifier", "operator", "setter":
		return a.text(n)
	case "scope_resolution":
		if name := n.ChildByFieldName("name"); name != nil {
			return a.constLeaf(name)
		}
	}
	return a.text(n)
}

func (a *TreeSitterAdapter) NodeBody(n *sitter.Node) *sitter.Node {
	if n == nil {
		return nil
	}
	if a.isDefineMethodCall(n) {
		if blk := a.defineMethodBlock(n); blk != nil {
			if body := blk.ChildByFieldName("body"); body != nil {
				return body
			}
			if bb := firstChildOfType(blk, "block_body"); bb != nil {
				return bb
			}
			return firstChildOfType(blk, "body_statement")
		}
	}
	if body := n.ChildByFieldName("body"); body != nil {
		return body
	}
	return firstChildOfType(n, "body_statement")
}

func (a *TreeSitterAdapter) NodeParams(n *sitter.Node) *sitter.Node {
	if n == nil {
		return nil
	}
	if a.isDefineMethodCall(n) {
		// `->(arg) {}` keeps its parameters on the lambda node; the other
		// lambda-like forms keep them on the block.
		if arg := a.argument(n, 1); arg != nil && arg.Kind() == "lambda" {
			if p := arg.ChildByFieldName("parameters"); p != nil {
				return p
			}
		}
		if blk := a.defineMethodBlock(n); blk != nil {
			if p := blk.ChildByFieldName("parameters"); p != nil {
				return p
			}
			return firstChildOfType(blk, "block_parameters")
		}
	}
	if p := n.ChildByFieldName("parameters"); p != nil {
		return p
	}
	return firstChildOfType(n, "method_parameters")
}

func (a *TreeSitterAdapter) EachParamIdent(params *sitter.Node, yield func(string)) {
	if params == nil {
		return
	}
	for i := uint(0); i < params.NamedChildCount(); i++ {
		if name := a.paramName(params.NamedChild(i)); name != "" {
			yield(name)
		}
	}
}

func (a *TreeSitterAdapter) paramName(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier":
		return a.text(n)
	case "optional_parameter", "keyword_parameter", "splat_parameter",
		"hash_splat_parameter", "block_parameter", "keyword_splat_nil":
		if name := n.ChildByFieldName("name"); name != nil {
			return a.text(name)
		}
		return ""
	case "forward_parameter":
		return ""
	}
	if name := n.ChildByFieldName("name"); name != nil {
		return a.text(name)
	}
	return ""
}

// ModuleNameFromPath leaves the file namespace empty: Ruby modules are declared
// in the source, not implied by the path the way a Python package is.
func (a *TreeSitterAdapter) ModuleNameFromPath(path string) string {
	return ""
}

func (a *TreeSitterAdapter) AttachQualified(parentClass, fn string) string {
	if parentClass == "" {
		return fn
	}
	return parentClass + "." + fn
}

func (a *TreeSitterAdapter) EachChildBody(body *sitter.Node, yield func(*sitter.Node)) {
	if body == nil {
		return
	}
	for i := uint(0); i < body.ChildCount(); i++ {
		yield(body.Child(i))
	}
}

func (a *TreeSitterAdapter) NodeQualifiedName(n *sitter.Node) (string, string) {
	if n == nil {
		return "", ""
	}
	short := a.NodeName(n)
	if short == "" {
		return "", ""
	}
	if a.IsClass(n) {
		if name := n.ChildByFieldName("name"); name != nil && name.Kind() == "scope_resolution" {
			return short, a.scopePath(name)
		}
		return short, a.qualify(a.moduleClassChain(n), short)
	}
	if a.IsFunction(n) {
		// Methods use '.' (AttachQualified); modules and classes keep '::'.
		return short, a.AttachQualified(a.moduleClassChain(n), short)
	}
	return short, short
}

// moduleClassChain returns the "::"-joined names of the module and class
// blocks enclosing n, outermost first.
func (a *TreeSitterAdapter) moduleClassChain(n *sitter.Node) string {
	var parts []string
	for p := n.Parent(); p != nil; p = p.Parent() {
		switch p.Kind() {
		case "class", "module":
			name := p.ChildByFieldName("name")
			if name == nil {
				continue
			}
			if name.Kind() == "scope_resolution" {
				parts = append([]string{a.scopePath(name)}, parts...)
			} else {
				parts = append([]string{a.constLeaf(name)}, parts...)
			}
		}
	}
	return strings.Join(parts, "::")
}

func (a *TreeSitterAdapter) scopePath(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	if n.Kind() != "scope_resolution" {
		return a.constLeaf(n)
	}
	name := a.constLeaf(n.ChildByFieldName("name"))
	scope := n.ChildByFieldName("scope")
	if scope == nil {
		// Absolute ::Foo is still the top-level name Foo for indexing.
		return name
	}
	head := a.scopePath(scope)
	if head == "" {
		return name
	}
	return head + "::" + name
}

func (a *TreeSitterAdapter) qualify(ns, name string) string {
	if ns == "" {
		return name
	}
	if name == "" {
		return ns
	}
	return ns + "::" + name
}

func (a *TreeSitterAdapter) Superclasses(n *sitter.Node) []*pb.Name {
	if n == nil || !a.IsClass(n) {
		return nil
	}
	super := n.ChildByFieldName("superclass")
	if super == nil {
		super = firstChildOfType(n, "superclass")
	}
	if super == nil {
		return nil
	}
	var target *sitter.Node
	for i := uint(0); i < super.NamedChildCount(); i++ {
		ch := super.NamedChild(i)
		if ch.Kind() == "constant" || ch.Kind() == "scope_resolution" {
			target = ch
			break
		}
	}
	if target == nil {
		return nil
	}
	ns, name := a.splitConst(target)
	if name == "" {
		return nil
	}
	qualified := name
	if ns != "" {
		qualified = ns + "::" + name
	}
	return []*pb.Name{{Short: name, Qualified: qualified}}
}

func (a *TreeSitterAdapter) splitConst(n *sitter.Node) (namespace, name string) {
	if n == nil {
		return "", ""
	}
	switch n.Kind() {
	case "constant":
		return "", a.text(n)
	case "scope_resolution":
		name = a.constLeaf(n.ChildByFieldName("name"))
		if scope := n.ChildByFieldName("scope"); scope != nil {
			namespace = a.scopePath(scope)
		}
		// Absolute ::Foo → ("", "Foo"): leading :: is top-level, not part of the name.
		return namespace, name
	default:
		return "", a.constLeaf(n)
	}
}

// rubyDecisions maps the Ruby grammar onto the shared complexity model.
//
// Modifier forms (`if_modifier`, `while_modifier`, …) are the same decision as
// their statement counterparts, listed again under Shorthand so cognitive
// complexity does not nest them. `else` under `case` / `case_match` is demoted
// to Default by Decision: it is the catch-all arm, not a nested branch.
var rubyDecisions = &Treesitter.DecisionSpec{
	Language: grammar,
	If:       []string{"if", "unless", "if_modifier", "unless_modifier"},
	Elif:     []string{"elsif"},
	Else:     []string{"else"},
	Loop:     []string{"while", "until", "for", "while_modifier", "until_modifier"},
	Switch:   []string{"case", "case_match"},
	Case:     []string{"when", "in_clause"},
	Catch:    []string{"rescue", "rescue_modifier"},
	Ternary:  []string{"conditional"},
	Logical:  []string{"binary"},
	Ops:      []string{"&&", "||", "and", "or"},
	Shorthand: []string{
		"if_modifier", "unless_modifier", "while_modifier", "until_modifier", "rescue_modifier",
		// A safe-navigation call (`x&.y`) and a short-circuit assignment (`x ||= y`,
		// `x &&= y`) open a branch, so they count for cyclomatic complexity, but
		// they read as one expression: cognitive complexity neither counts nor
		// nests them (SonarSource's null-coalescing rule).
		"call", "operator_assignment",
	},
}

func (a *TreeSitterAdapter) Decision(n *sitter.Node) Treesitter.DecisionKind {
	// Named nodes only: keyword tokens share Kind() with if/unless/while.
	if n == nil || !n.IsNamed() {
		return Treesitter.DecNone
	}
	if n.Kind() == "else" {
		if p := n.Parent(); p != nil {
			switch p.Kind() {
			case "case", "case_match":
				return Treesitter.DecDefault
			}
		}
	}
	// Safe navigation (`x&.y`) and short-circuit assignment (`x ||= y`, `x &&= y`)
	// are real branches. The grammar spells them as a `call` / `operator_assignment`
	// carrying an `operator` field rather than as a dedicated decision node, so they
	// are recognised here. They count +1 cyclomatic and 0 cognitive (see Shorthand).
	switch n.Kind() {
	case "call":
		if op := n.ChildByFieldName("operator"); op != nil && a.text(op) == "&." {
			return Treesitter.DecIf
		}
	case "operator_assignment":
		if op := n.ChildByFieldName("operator"); op != nil {
			switch a.text(op) {
			case "||=", "&&=":
				return Treesitter.DecIf
			}
		}
	}
	return rubyDecisions.Classify(n, a.src)
}

func (a *TreeSitterAdapter) LogicalOperator(n *sitter.Node) string {
	return rubyDecisions.LogicalOperator(n, a.src)
}

func (a *TreeSitterAdapter) IsShorthand(n *sitter.Node) bool {
	return rubyDecisions.IsShorthand(n)
}

func (a *TreeSitterAdapter) IsGrouping(n *sitter.Node) bool {
	return n != nil && n.Kind() == "parenthesized_statements"
}

// SameLineElseIf marks Ruby's brace-less grammar: an `else` whose `if` opens on
// a later row is a nested if, not an else-if continuation (see Treesitter's
// SameLineElseIf).
func (a *TreeSitterAdapter) SameLineElseIf() {}

// rubyStatements maps the Ruby grammar onto the shared logical-lines model.
//
// There is no expression_statement node: a bare call or literal is an
// instruction only when it sits in body position. Assignments are local
// declarations so a class attribute is left out by the enclosing-scope rule.
// `require` / `require_relative` are imports, not statements.
var rubyStatements = &Treesitter.StatementSpec{
	Language: grammar,
	Statement: []string{
		"return", "break", "next", "redo", "retry", "yield",
		"if", "unless", "elsif", "if_modifier", "unless_modifier",
		"while", "until", "for", "while_modifier", "until_modifier",
		"case", "case_match", "begin",
		"conditional", "rescue_modifier",
		"match_pattern", "test_pattern",
	},
	LocalDeclaration: []string{
		"assignment", "operator_assignment",
	},
}

func (a *TreeSitterAdapter) Statement(n *sitter.Node) Treesitter.StatementKind {
	if n == nil || !n.IsNamed() {
		return Treesitter.NotAStatement
	}
	if n.Kind() == "call" {
		if a.isRequireCall(n) {
			return Treesitter.NotAStatement
		}
		if isBodyPosition(n) {
			return Treesitter.IsStatement
		}
		return Treesitter.NotAStatement
	}
	if kind := rubyStatements.Classify(n); kind != Treesitter.NotAStatement {
		return kind
	}
	if isExpressionStatement(n) {
		return Treesitter.IsStatement
	}
	return Treesitter.NotAStatement
}

func (a *TreeSitterAdapter) isRequireCall(n *sitter.Node) bool {
	return len(a.requireImports(n)) > 0
}

func isBodyPosition(n *sitter.Node) bool {
	parent := n.Parent()
	if parent == nil {
		return false
	}
	switch parent.Kind() {
	case "body_statement", "block_body", "then", "else", "ensure", "do", "begin", "program":
		return true
	}
	return false
}

func isExpressionStatement(n *sitter.Node) bool {
	if !isBodyPosition(n) {
		return false
	}
	switch n.Kind() {
	case "identifier", "constant", "instance_variable", "class_variable", "global_variable",
		"scope_resolution", "binary", "unary", "array", "hash", "string", "integer", "float",
		"simple_symbol", "hash_key_symbol", "regex", "lambda", "parenthesized_statements",
		"true", "false", "nil", "self":
		return true
	}
	return false
}

// CommentSyntax declares Ruby comment tokens: "#" for line comments, and
// =begin/=end only when they open the line at column zero. A mid-line
// "=begin" is the keyword begin, not a comment block.
func (a *TreeSitterAdapter) CommentSyntax() engine.CommentSyntax {
	return engine.CommentSyntax{
		Line:              []string{"#"},
		BlockOpen:         "=begin",
		BlockClose:        "=end",
		BlockAtColumnZero: true,
		Quote:             []rune{'"', '\''},
	}
}

func (a *TreeSitterAdapter) Imports(n *sitter.Node) []Treesitter.ImportItem {
	if n == nil {
		return nil
	}
	switch n.Kind() {
	case "call":
		return a.requireImports(n)
	case "class":
		return a.classDeclImports(n)
	case "constant":
		if parent := n.Parent(); parent != nil {
			if parent.Kind() == "scope_resolution" {
				return nil
			}
			if parent.Kind() == "class" || parent.Kind() == "module" {
				if name := parent.ChildByFieldName("name"); name != nil && Treesitter.SameNode(name, n) {
					return nil
				}
			}
		}
		if isAssignmentTarget(n) {
			return nil
		}
		name := a.text(n)
		if name == "" {
			return nil
		}
		return []Treesitter.ImportItem{{Name: name}}
	case "scope_resolution":
		if parent := n.Parent(); parent != nil && parent.Kind() == "scope_resolution" {
			return nil
		}
		if parent := n.Parent(); parent != nil {
			switch parent.Kind() {
			case "class", "module":
				if name := parent.ChildByFieldName("name"); name != nil && Treesitter.SameNode(name, n) {
					return nil
				}
			}
		}
		if isAssignmentTarget(n) {
			return nil
		}
		ns, name := a.splitConst(n)
		if name == "" {
			return nil
		}
		return []Treesitter.ImportItem{{Module: ns, Name: name}}
	}
	return nil
}

// isAssignmentTarget reports a constant written on the left of = / += / ...
// (including entries of a left_assignment_list), which defines rather than uses it.
func isAssignmentTarget(n *sitter.Node) bool {
	if n == nil {
		return false
	}
	parent := n.Parent()
	if parent == nil {
		return false
	}
	switch parent.Kind() {
	case "assignment", "operator_assignment":
		left := parent.ChildByFieldName("left")
		return left != nil && Treesitter.SameNode(left, n)
	case "left_assignment_list":
		gp := parent.Parent()
		if gp == nil || (gp.Kind() != "assignment" && gp.Kind() != "operator_assignment") {
			return false
		}
		left := gp.ChildByFieldName("left")
		return left != nil && Treesitter.SameNode(left, parent)
	}
	return false
}

func (a *TreeSitterAdapter) requireImports(n *sitter.Node) []Treesitter.ImportItem {
	if n.ChildByFieldName("receiver") != nil {
		return nil
	}
	method := n.ChildByFieldName("method")
	if method == nil {
		return nil
	}
	kind := a.text(method)
	if kind != "require" && kind != "require_relative" {
		return nil
	}
	specs := a.stringArgs(n.ChildByFieldName("arguments"))
	if len(specs) == 0 {
		return nil
	}
	items := make([]Treesitter.ImportItem, 0, len(specs))
	for _, spec := range specs {
		items = append(items, Treesitter.ImportItem{Module: spec, Form: kind})
	}
	return items
}

func (a *TreeSitterAdapter) stringArgs(args *sitter.Node) []string {
	if args == nil {
		return nil
	}
	var out []string
	for i := uint(0); i < args.NamedChildCount(); i++ {
		ch := args.NamedChild(i)
		if ch == nil {
			continue
		}
		if ch.Kind() == "string" || ch.Kind() == "string_content" {
			if s := a.stringValue(ch); s != "" {
				out = append(out, s)
			}
			continue
		}
		if content := firstChildOfType(ch, "string_content"); content != nil {
			if s := a.text(content); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func (a *TreeSitterAdapter) stringValue(n *sitter.Node) string {
	if n == nil {
		return ""
	}
	if n.Kind() == "string_content" {
		return a.text(n)
	}
	if content := firstChildOfType(n, "string_content"); content != nil {
		return a.text(content)
	}
	raw := a.text(n)
	return strings.Trim(raw, `"'`)
}

func (a *TreeSitterAdapter) classDeclImports(n *sitter.Node) []Treesitter.ImportItem {
	super := n.ChildByFieldName("superclass")
	if super == nil {
		return nil
	}
	for i := uint(0); i < super.NamedChildCount(); i++ {
		ch := super.NamedChild(i)
		if ch.Kind() == "constant" || ch.Kind() == "scope_resolution" {
			ns, name := a.splitConst(ch)
			if name == "" {
				return nil
			}
			return []Treesitter.ImportItem{{Module: ns, Name: name}}
		}
	}
	return nil
}

// rubyOperatorTokens lists the anonymous token types counted as Halstead
// operators: arithmetic, comparison, assignment, bitwise, the selector, the
// scope resolution, and the keywords that drive the control flow. Keywords
// count as operators: without them, a body made of plain statements
// ("return items") would hold none at all, and its Halstead volume would
// collapse to zero.
var rubyOperatorTokens = map[string]bool{
	"+": true, "-": true, "*": true, "/": true, "%": true, "**": true,
	"==": true, "!=": true, "<": true, ">": true, "<=": true, ">=": true, "<=>": true, "===": true, "=~": true, "!~": true,
	"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true, "**=": true,
	"||=": true, "&&=": true, "|=": true, "&=": true, "^=": true, "<<=": true, ">>=": true,
	"&&": true, "||": true, "and": true, "or": true, "not": true, "!": true,
	"&": true, "|": true, "^": true, "<<": true, ">>": true, "~": true,
	".": true, "&.": true, "::": true, "..": true, "...": true,
	"?": true, ":": true, ",": true, "[": true,
	"if": true, "unless": true, "elsif": true, "else": true, "case": true, "when": true, "in": true,
	"while": true, "until": true, "for": true, "do": true,
	"break": true, "next": true, "redo": true, "retry": true, "return": true, "yield": true,
	"begin": true, "rescue": true, "ensure": true, "end": true,
	"def": true, "class": true, "module": true, "alias": true, "undef": true,
	"super": true, "self": true, "defined?": true,
}

// rubyOperandTypes lists the named node types counted as Halstead operands:
// identifiers, constants, variables and literals. String content is counted
// rather than the whole string node, so quotes are ignored.
var rubyOperandTypes = map[string]bool{
	"identifier": true, "constant": true, "instance_variable": true,
	"class_variable": true, "global_variable": true,
	"integer": true, "float": true, "complex": true, "rational": true,
	"string_content": true, "simple_symbol": true, "hash_key_symbol": true,
	"true": true, "false": true, "nil": true, "self": true,
}

var rubyCallTypes = map[string]bool{"call": true}

// rubyOperandSpec prunes the method name field (not an LCOM operand) and
// strips a leading "@" so @items and items name the same attribute.
var rubyOperandSpec = Treesitter.OperandSpec{
	OperatorTokens: rubyOperatorTokens,
	OperandTypes:   rubyOperandTypes,
	CallTypes:      rubyCallTypes,
	PruneFields:    map[string]bool{"name": true},
	Normalize:      func(s string) string { return strings.TrimPrefix(s, "@") },
}

// ExtractOperatorsOperands collects Halstead operators and operands from the
// AST within the given 1-based inclusive line range.
func (a *TreeSitterAdapter) ExtractOperatorsOperands(src []byte, startLine, endLine int) ([]string, []string) {
	root, source := a.ensureRoot(src)
	if root == nil {
		return nil, nil
	}
	if fn := findCovering(root, startLine, endLine, a.IsFunction); fn != nil {
		return rubyOperandSpec.ExtractFrom(fn, source, startLine, endLine)
	}
	return rubyOperandSpec.Extract(root, source, startLine, endLine)
}

func findCovering(root *sitter.Node, startLine, endLine int, match func(*sitter.Node) bool) *sitter.Node {
	var found *sitter.Node
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		nStart := int(n.StartPosition().Row) + 1
		nEnd := int(n.EndPosition().Row) + 1
		if nStart <= startLine && nEnd >= endLine && match(n) {
			found = n
		}
		for i := uint(0); i < n.ChildCount(); i++ {
			walk(n.Child(i))
		}
	}
	walk(root)
	return found
}

// ExtractMethodCalls returns the methods called within the given 1-based
// inclusive line range. Operator methods (`+`, `[]`) are left out: they are
// not cohesion signals the way a named call is.
func (a *TreeSitterAdapter) ExtractMethodCalls(src []byte, startLine, endLine int) []string {
	root, _ := a.ensureRoot(src)
	if root == nil {
		return nil
	}
	var calls []string
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		line := int(n.StartPosition().Row) + 1
		if line >= startLine && line <= endLine && n.Kind() == "call" {
			if method := n.ChildByFieldName("method"); method != nil {
				name := a.text(method)
				if name != "" && !operatorName(name) {
					calls = append(calls, name)
				}
			}
		}
		for i := uint(0); i < n.ChildCount(); i++ {
			walk(n.Child(i))
		}
	}
	walk(root)
	return calls
}

// operatorName reports whether a method name is a pure symbol (an operator
// such as "+", "[]" or "<=>") rather than a named method. A name is named iff
// it holds an identifier character: setters ("x=") and bang/question methods
// ("save!", "empty?") carry a letter, the symbolic operators carry none. So
// "!", "?" and "=" must not count as name characters, or the comparison and
// assignment operators ("==", "<=>", "=~") read as named calls.
func operatorName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func firstChildOfType(n *sitter.Node, t string) *sitter.Node {
	if n == nil {
		return nil
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		ch := n.Child(i)
		if ch != nil && ch.Kind() == t {
			return ch
		}
	}
	return nil
}
