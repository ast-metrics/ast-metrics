package treesitter

import (
	pb "github.com/ast-metrics/ast-metrics/pb"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Prefer the exact function body when available. A line range can span
// multiple methods on the same line and include nested declarations.
func (v *Visitor) methodCalls(body *sitter.Node, start, end int) []*pb.StmtMethodCall {
	var names []string
	switch adapter := v.ad.(type) {
	case interface{ MethodCallsInBody(*sitter.Node) []string }:
		if body != nil {
			names = adapter.MethodCallsInBody(body)
		}
	case interface {
		ExtractMethodCalls([]byte, int, int) []string
	}:
		names = adapter.ExtractMethodCalls(v.joined, start, end)
	}
	var result []*pb.StmtMethodCall
	for _, name := range names {
		result = append(result, &pb.StmtMethodCall{Name: name})
	}
	return result
}

// SelfCalls collects only direct self.method() calls. The receiver of a
// chained call (self.client.fetch()) is the client, not the current object.
func SelfCalls(body *sitter.Node, src []byte, call, member, receiver, method string) []string {
	var calls []string
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		switch n.Kind() {
		// A lambda or a closure runs on the object of the method around it.
		case "function_definition", "function_item", "class_definition", "impl_item":
			return
		case call:
			fn := n.ChildByFieldName("function")
			if fn != nil && fn.Kind() == member {
				obj, name := fn.ChildByFieldName(receiver), fn.ChildByFieldName(method)
				if obj != nil && name != nil && !name.IsMissing() && nodeText(src, obj) == "self" {
					calls = append(calls, "this."+nodeText(src, name))
				}
			}
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(body)
	return calls
}
