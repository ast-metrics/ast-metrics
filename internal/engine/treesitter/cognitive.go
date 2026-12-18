package treesitter

import (
	"strings"

	"github.com/ast-metrics/ast-metrics/pb"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

const parenthesizedExpression = "parenthesized_expression"

// GroupingAware names the nodes that wrap an expression the way parentheses
// do: they change nothing about control flow, so a boolean run continues
// through them. Most grammars call that node parenthesized_expression; Ruby
// spells it parenthesized_statements.
type GroupingAware interface {
	IsGrouping(*sitter.Node) bool
}

func (v *Visitor) isGrouping(n *sitter.Node) bool {
	if n == nil {
		return false
	}
	if ga, ok := v.ad.(GroupingAware); ok {
		return ga.IsGrouping(n)
	}
	return n.Kind() == parenthesizedExpression
}

// CognitiveStep is one contribution to the cognitive score of a function.
type CognitiveStep struct {
	Line   int
	Kind   string
	Points int32
}

// Cognitive complexity model shared by every language.
//
// AST Metrics implements SonarSource's measure (G. Ann Campbell, "Cognitive
// Complexity", 2017), read off the same decision kinds as the cyclomatic model
// in decision.go. The only thing a language adapter adds for it is its
// shorthand (DecisionSpec.Shorthand):
//
//	construct                                  increment
//	if, loop, switch / match, catch, ternary   1 + nesting, and nests its body
//	elseif / elif / else if, else              1, and nests its body
//	case label, match arm, default             0  (the switch already paid)
//	run of like boolean operators              1  (a && b && c: 1; a || b && c || d: 3)
//	shorthand (Rust ?, a comprehension clause) 0
//
// Nesting is the number of nesting constructs around a node within its
// function. An else-if continues its chain: it sits at the nesting of the if
// that starts it, not one level deeper. Only the body of an if or else-if is
// nested, not its condition; a loop, a switch or a ternary nests all it holds,
// its condition included, as SonarSource's Java analyzer does.
//
// Shorthand follows the specification's rule that a construct collapsing
// several statements into one readable expression adds nothing, as its
// null-coalescing example does. It still counts for cyclomatic complexity: it
// is a branch, only an easy one to read.
//
// A function declared inside another is scored on its own, as for cyclomatic
// complexity, so that no aggregate counts it twice. A closure the adapter does
// not treat as a function (a Go function literal, a Java or C# lambda, a PHP or
// Rust closure) is part of the function around it: its branches count there,
// one level deeper, as the specification nests what a lambda holds.
//
// Two more things break the flow without being a decision, and add 1 each
// whatever the nesting: a call of the function to itself, and a jump to a
// label (goto, break or continue naming where to go).
func (v *Visitor) cognitiveComplexity(fn *sitter.Node, decl *pb.StmtFunction) int32 {
	var score int32
	add := func(node *sitter.Node, kind string, points int32) {
		score += points
		if v.CognitiveSteps != nil && points > 0 {
			step := CognitiveStep{int(node.StartPosition().Row) + 1, kind, points}
			v.CognitiveSteps[decl] = append(v.CognitiveSteps[decl], step)
		}
	}
	var visit func(n *sitter.Node, nesting int32, elseIf bool)

	children := func(n *sitter.Node, each func(ch *sitter.Node)) {
		for i := uint(0); i < n.ChildCount(); i++ {
			if ch := n.Child(i); ch != nil && !v.isScopeBoundary(ch) {
				each(ch)
			}
		}
	}

	visit = func(n *sitter.Node, nesting int32, elseIf bool) {
		switch kind := v.cognitiveKind(n); kind {
		case DecIf:
			label := "If"
			if elseIf {
				label = "Else if"
			}
			add(n, label, ifIncrement(nesting, elseIf))
			body := ifBody(n)
			children(n, func(ch *sitter.Node) {
				switch {
				case v.continuesChain(n, ch):
					visit(ch, nesting, v.cognitiveKind(ch) == DecIf)
				case comesBefore(ch, body):
					visit(ch, nesting, false)
				default:
					visit(ch, nesting+1, false)
				}
			})
		case DecElse:
			if inner := v.elseIfIn(n); inner != nil {
				children(n, func(ch *sitter.Node) { visit(ch, nesting, SameNode(ch, inner)) })
				return
			}
			add(n, "Else", 1)
			children(n, func(ch *sitter.Node) { visit(ch, nesting+1, false) })
		case DecElif:
			add(n, "Else if", 1)
			body := ifBody(n)
			children(n, func(ch *sitter.Node) {
				switch {
				case v.continuesChain(n, ch):
					visit(ch, nesting, false)
				case comesBefore(ch, body):
					visit(ch, nesting, false)
				default:
					visit(ch, nesting+1, false)
				}
			})
		case DecLoop, DecSwitch, DecCatch, DecTernary:
			label := "Loop"
			switch kind {
			case DecSwitch:
				label = "Switch / match"
			case DecCatch:
				label = "Catch"
			case DecTernary:
				label = "Conditional expression"
			}
			add(n, label, 1+nesting)
			children(n, func(ch *sitter.Node) { visit(ch, nesting+1, false) })
		case DecLogical:
			if !v.insideRun(n) {
				add(n, "Boolean sequence", v.operatorRuns(n))
			}
			children(n, func(ch *sitter.Node) { visit(ch, nesting, false) })
		default:
			if v.jumps(n) {
				add(n, "Labeled jump", 1)
			} else if v.recurses(n, fn) {
				add(n, "Recursive call", 1)
			}
			if closures[n.Kind()] {
				children(n, func(ch *sitter.Node) { visit(ch, nesting+1, false) })
				return
			}
			children(n, func(ch *sitter.Node) { visit(ch, nesting, false) })
		}
	}

	children(fn, func(ch *sitter.Node) { visit(ch, 0, false) })
	return score
}

// jumps reports a jump that names where it goes: a goto, or a break or a
// continue with a label, or in PHP with the number of loops to leave.
func (v *Visitor) jumps(n *sitter.Node) bool {
	switch n.Kind() {
	case "goto_statement":
		return true
	case "break_statement", "continue_statement", "break_expression", "continue_expression":
		for i := uint(0); i < n.NamedChildCount(); i++ {
			switch n.NamedChild(i).Kind() {
			case "label_name", "statement_identifier", "identifier", "label", "integer":
				return true
			}
		}
	}
	return false
}

// calls are the nodes that call a function, in the grammars the engines read.
var calls = map[string]bool{
	"call_expression":          true, // Go, TypeScript, Rust, C++
	"call":                     true, // Python
	"function_call_expression": true, // PHP
	"member_call_expression":   true, // PHP
	"scoped_call_expression":   true, // PHP
	"method_invocation":        true, // Java
	"invocation_expression":    true, // C#
}

// itself are the ways a method names the object it runs on.
var itself = map[string]bool{"this": true, "self": true, "$this": true, "static": true, "Self": true, "cls": true}

// recurses reports a call of the function fn to itself: its bare name, or
// its name on the object the method runs on. A call through another object
// is another object's method, and is not counted.
func (v *Visitor) recurses(n, fn *sitter.Node) bool {
	if !calls[n.Kind()] {
		return false
	}
	name := v.ad.NodeName(fn)
	if name == "" {
		return false
	}
	text := func(x *sitter.Node) string {
		if x == nil {
			return ""
		}
		return string(v.src[x.StartByte():x.EndByte()])
	}
	callee := n.ChildByFieldName("function")
	if callee == nil {
		// Java and PHP name the method and its object apart.
		method := text(n.ChildByFieldName("name"))
		if method != name {
			return false
		}
		object := n.ChildByFieldName("object")
		if object == nil {
			object = n.ChildByFieldName("scope")
		}
		return object == nil || itself[text(object)]
	}
	written := text(callee)
	if written == name {
		return true
	}
	cut := strings.LastIndexAny(written, ".:>")
	if cut < 0 || written[cut+1:] != name {
		return false
	}
	on := strings.TrimRight(written[:cut], ".:->")
	if itself[on] {
		return true
	}
	// Go names the receiver in the signature.
	if receiver := fn.ChildByFieldName("receiver"); receiver != nil && receiver.NamedChildCount() > 0 {
		if declared := receiver.NamedChild(0).ChildByFieldName("name"); declared != nil {
			return text(declared) == on
		}
	}
	return false
}

// DefaultOperatorAware is implemented by an adapter whose language gives a
// default value with a boolean operator, as JavaScript does with `a || b`.
// SonarSource's analyzer for that language leaves the operator out of the
// count, and so does this one.
type DefaultOperatorAware interface {
	IsDefaultOperator(operator string) bool
}

// closures are the nodes that hold code of their own without being a function
// of the model: what they hold reads one level deeper. A node an adapter
// treats as a function never gets here, it is a scope of its own.
var closures = map[string]bool{
	"func_literal":                           true, // Go
	"lambda_expression":                      true, // Java, C#, C++
	"anonymous_method_expression":            true, // C#
	"anonymous_function":                     true, // PHP
	"anonymous_function_creation_expression": true, // PHP, older grammars
	"arrow_function":                         true, // PHP
	"closure_expression":                     true, // Rust
	"lambda":                                 true, // Python
	"function_expression":                    true, // TypeScript
}

// cognitiveKind is the decision kind of a node, with shorthand worth nothing.
func (v *Visitor) cognitiveKind(n *sitter.Node) DecisionKind {
	kind := v.ad.Decision(n)
	if kind == DecNone {
		return kind
	}
	if sa, ok := v.ad.(ShorthandAware); ok && sa.IsShorthand(n) {
		return DecNone
	}
	return kind
}

func ifIncrement(nesting int32, elseIf bool) int32 {
	if elseIf {
		return 1
	}
	return 1 + nesting
}

// ifBody returns the branch an if or elif runs when its condition holds.
func ifBody(n *sitter.Node) *sitter.Node {
	if body := n.ChildByFieldName("consequence"); body != nil {
		return body
	}
	return n.ChildByFieldName("body")
}

// comesBefore reports whether ch starts before body. Among the children of an
// if, that is its condition and, in Go, its initializer.
func comesBefore(ch, body *sitter.Node) bool {
	return body != nil && ch.StartByte() < body.StartByte()
}

// continuesChain reports whether ch, a child of the if statement n, is the
// rest of its chain: an else or elif clause, or the else branch held in the
// `alternative` field by grammars without an else node (Go, Java, C#), where
// an else-if is an if statement in that field.
func (v *Visitor) continuesChain(n, ch *sitter.Node) bool {
	switch v.cognitiveKind(ch) {
	case DecElse, DecElif:
		return true
	}
	alt := n.ChildByFieldName("alternative")
	return alt != nil && alt.StartByte() == ch.StartByte() && alt.EndByte() == ch.EndByte()
}

// NestedElseIf marks a grammar with no `else if` continuation. Ruby: `else`
// then `if` is a nested if on any row; `elsif` continues the chain. Braced
// grammars (TypeScript, Rust, PHP) do not implement it.
type NestedElseIf interface {
	NestedElseIf()
}

// elseIfIn returns the if statement an else clause holds directly, the shape
// of `else if` in grammars with an else node (TypeScript, Rust), or nil for a
// plain else. A branch that does not start with the `else` keyword is the block
// held in the `alternative` field by grammars without an else node (Go, Java,
// C#): an if among its statements is nested in the else, not an else-if.
// NestedElseIf never continues through `else` + `if`.
func (v *Visitor) elseIfIn(n *sitter.Node) *sitter.Node {
	if _, nested := v.ad.(NestedElseIf); nested {
		return nil
	}
	first := n.Child(0)
	if first == nil || first.Kind() != "else" {
		return nil
	}
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if ch := n.NamedChild(i); v.cognitiveKind(ch) == DecIf {
			return ch
		}
	}
	return nil
}

// insideRun reports whether a boolean operator is an operand of another one,
// parentheses aside, and so was already counted with the outermost.
func (v *Visitor) insideRun(n *sitter.Node) bool {
	parent := n.Parent()
	for parent != nil && v.isGrouping(parent) {
		parent = parent.Parent()
	}
	return parent != nil && v.ad.Decision(parent) == DecLogical
}

// operatorRuns counts the runs of like operators in a boolean expression, read
// in source order and through parentheses: `a || b && c || d` holds three,
// though its tree joins the two || under one parent.
func (v *Visitor) operatorRuns(n *sitter.Node) int32 {
	var runs int32
	// An operator a language uses to give a default value reads as one, and
	// adds nothing: it still ends the run of the operator before it.
	reads := func(string) bool { return false }
	if da, ok := v.ad.(DefaultOperatorAware); ok {
		reads = da.IsDefaultOperator
	}
	previous := ""
	var walk func(e *sitter.Node)
	walk = func(e *sitter.Node) {
		for e != nil && v.isGrouping(e) && e.NamedChildCount() == 1 {
			e = e.NamedChild(0)
		}
		if e == nil || v.ad.Decision(e) != DecLogical {
			return
		}
		walk(e.ChildByFieldName("left"))
		if op := v.logicalOperator(e); op != previous {
			if !reads(op) {
				runs++
			}
			previous = op
		}
		walk(e.ChildByFieldName("right"))
	}
	walk(n)
	return runs
}

func (v *Visitor) logicalOperator(n *sitter.Node) string {
	if lo, ok := v.ad.(interface {
		LogicalOperator(*sitter.Node) string
	}); ok {
		return lo.LogicalOperator(n)
	}
	return ""
}
