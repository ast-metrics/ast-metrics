package architecture

import (
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/engine/treesitter"
	"github.com/ast-metrics/ast-metrics/internal/engine/typescript"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// A TS module's path is part of its public import, even within one directory.
func (ds declarations) readTypeScript(file string, src []byte) bool {
	parsed, err := treesitter.Parse(typescript.AdapterForFile(file, src), src)
	if err != nil {
		return false
	}
	defer parsed.Close()
	if parsed.Root.HasError() {
		return false
	}
	module := tsModule{src: src, locals: map[string]*tsDeclaration{}, names: map[string]string{}}
	for i, n := uint(0), parsed.Root.NamedChildCount(); i < n; i++ {
		statement := parsed.Root.NamedChild(i)
		if statement.Kind() == "export_statement" {
			module.export(statement)
		} else {
			module.collect(statement, false, false)
		}
	}
	for name, local := range module.names {
		entry := module.locals[local]
		if entry == nil {
			continue
		}
		item := Export{Name: name, Kind: entry.kind, File: file, Line: entry.line}
		ds[file+"\x00"+name] = declaration{item, entry.signature.String()}
	}
	return true
}

type tsDeclaration struct {
	kind      string
	line      int
	signature strings.Builder
}

type tsModule struct {
	src    []byte
	locals map[string]*tsDeclaration
	names  map[string]string // exported name to local name
}

func (s tsModule) export(statement *sitter.Node) {
	if statement.ChildByFieldName("source") != nil {
		return
	} // another module
	isDefault := false
	for i, n := uint(0), statement.ChildCount(); i < n; i++ {
		child := statement.Child(i)
		switch child.Kind() {
		case "default":
			isDefault = true
		case "export_clause":
			s.aliases(child)
			return
		}
	}
	if node := statement.ChildByFieldName("declaration"); node != nil {
		s.collect(node, true, isDefault)
	} else if value := statement.ChildByFieldName("value"); isDefault && value != nil {
		if value.Kind() == "identifier" {
			s.names["default"] = value.Utf8Text(s.src)
			return
		}
		s.collect(value, true, true)
	}
}

func (s tsModule) aliases(clause *sitter.Node) {
	for i, n := uint(0), clause.NamedChildCount(); i < n; i++ {
		spec := clause.NamedChild(i)
		name := spec.ChildByFieldName("name")
		if name == nil {
			continue
		}
		alias := spec.ChildByFieldName("alias")
		if alias == nil {
			alias = name
		}
		s.names[alias.Utf8Text(s.src)] = name.Utf8Text(s.src)
	}
}

func (s tsModule) collect(node *sitter.Node, exported, isDefault bool) {
	if node.Kind() == "ambient_declaration" {
		node = node.NamedChild(0)
	}
	if node == nil {
		return
	}
	switch node.Kind() {
	case "interface_declaration":
		s.add("interface", node, nil, exported, isDefault)
	case "type_alias_declaration":
		s.add("type", node, nil, exported, isDefault)
	case "function_signature", "function_declaration", "generator_function_declaration", "function_expression", "arrow_function":
		s.add("function", node, node.ChildByFieldName("body"), exported, isDefault)
	case "lexical_declaration", "variable_declaration":
		for i, n := uint(0), node.NamedChildCount(); i < n; i++ {
			variable := node.NamedChild(i)
			value := variable.ChildByFieldName("value")
			if value != nil && (value.Kind() == "arrow_function" || value.Kind() == "function_expression") {
				s.add("function", variable, value.ChildByFieldName("body"), exported, false)
			}
		}
	}
}

func (s tsModule) add(kind string, node, body *sitter.Node, exported, isDefault bool) {
	identifier := node.ChildByFieldName("name")
	local := "default"
	if identifier != nil {
		local = identifier.Utf8Text(s.src)
	} else if !isDefault {
		return
	}
	if isDefault {
		s.names["default"] = local
	} else if exported {
		s.names[local] = local
	}
	// Keep overloads and merged interfaces together, at their first line.
	entry := s.locals[local]
	if entry == nil {
		entry = &tsDeclaration{kind: kind, line: int(node.StartPosition().Row) + 1}
		s.locals[local] = entry
	}
	tsTokens(&entry.signature, node, body, identifier, s.src)
}

// Compare syntax tokens without comments or implementation bodies. Keeping
// token boundaries avoids treating two adjacent identifiers as a single name.
func tsTokens(out *strings.Builder, node, body, identifier *sitter.Node, src []byte) {
	if (body != nil && node.Id() == body.Id()) || (identifier != nil && node.Id() == identifier.Id()) {
		return
	}
	switch node.Kind() {
	case "comment", ";":
		return
	}
	// A positional parameter name is local. Preserve destructuring,
	// optional markers and type annotations.
	if node.Kind() == "required_parameter" || node.Kind() == "optional_parameter" {
		if pattern := node.ChildByFieldName("pattern"); pattern != nil && pattern.Kind() == "identifier" {
			identifier = pattern
			out.WriteString("parameter\x00")
		}
	}
	count := node.ChildCount()
	if count == 0 {
		out.WriteString(node.Utf8Text(src))
		out.WriteByte(0)
		return
	}
	for i := uint(0); i < count; i++ {
		child := node.Child(i)
		if child.Kind() == "," && (node.Kind() == "interface_body" || node.Kind() == "object_type") {
			continue
		}
		tsTokens(out, child, body, identifier, src)
	}
}
