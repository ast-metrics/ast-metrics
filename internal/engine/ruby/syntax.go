package ruby

// Names, requires, and boolean-operator runs. Kept beside the walker so the
// walk itself stays the statement traversal.

func className(n *pnode) (short, qualified string) {
	if path := n.one("constant_path"); path != nil {
		namespace, name := constRef(path)
		if name == "" {
			return n.Name, n.Name
		}
		if namespace == "" {
			return name, name
		}
		return name, namespace + "::" + name
	}
	return n.Name, n.Name
}

// constName reads a constant identifier. Prism usually emits name as a
// symbol/string on the node; some shapes put a constant_read_node under
// kids["name"] instead, so fall back to that child when Name is empty.
func constName(n *pnode) string {
	if n == nil {
		return ""
	}
	if n.Name != "" {
		return n.Name
	}
	if child := n.one("name"); child != nil {
		return constName(child)
	}
	return ""
}

func constRef(n *pnode) (namespace, name string) {
	if n == nil {
		return "", ""
	}
	switch n.T {
	case "constant_read_node":
		return "", constName(n)
	case "constant_path_node":
		name = constName(n)
		if parent := n.one("parent"); parent != nil {
			namespace = constQualified(parent)
		}
		return namespace, name
	default:
		return "", constName(n)
	}
}

func constQualified(n *pnode) string {
	if n == nil {
		return ""
	}
	switch n.T {
	case "constant_read_node":
		return constName(n)
	case "constant_path_node":
		name := constName(n)
		if parent := n.one("parent"); parent != nil {
			if head := constQualified(parent); head != "" {
				return head + "::" + name
			}
		}
		return name
	default:
		return ""
	}
}

func isRequire(n *pnode) bool {
	return n != nil && n.one("receiver") == nil && (n.Name == "require" || n.Name == "require_relative")
}

func stringArg(n *pnode) string {
	args := n.one("arguments")
	if args == nil {
		return ""
	}
	for _, arg := range args.list("arguments") {
		if arg != nil && arg.T == "string_node" {
			return arg.Unescaped
		}
	}
	return ""
}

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

func insideLogical(n *pnode) bool {
	parent := n.parent
	for parent != nil && transparent(parent) {
		parent = parent.parent
	}
	return parent != nil && (parent.T == "and_node" || parent.T == "or_node")
}

func transparent(n *pnode) bool {
	if n.T == "parentheses_node" {
		return true
	}
	return n.T == "statements_node" && n.parent != nil && n.parent.T == "parentheses_node"
}

// operatorRuns counts runs of like boolean operators left to right, through
// parentheses. `a || b && c || d` is three runs.
func operatorRuns(n *pnode) int32 {
	var runs int32
	previous := ""
	var walk func(*pnode)
	walk = func(e *pnode) {
		e = unwrapLogical(e)
		if e == nil || (e.T != "and_node" && e.T != "or_node") {
			return
		}
		walk(e.one("left"))
		if e.Op != previous {
			runs++
			previous = e.Op
		}
		walk(e.one("right"))
	}
	walk(n)
	return runs
}

func unwrapLogical(e *pnode) *pnode {
	for e != nil {
		if e.T == "parentheses_node" {
			e = e.one("body")
			continue
		}
		if e.T == "statements_node" && e.parent != nil && e.parent.T == "parentheses_node" {
			body := e.list("body")
			if len(body) == 1 {
				e = body[0]
				continue
			}
		}
		break
	}
	return e
}
