package rattle

import (
	"regexp"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// IsTestSource recognizes a test-only source file. In Rust, a production
// module often ends with an inline test module. An attribute applies only
// to the next item, so it must not turn the entire file into a test.
func (a *TreeSitterAdapter) IsTestSource(root *sitter.Node) bool {
	if root == nil {
		return false
	}
	pending, found := false, false
	for i := uint(0); i < root.NamedChildCount(); i++ {
		item := root.NamedChild(i)
		switch item.Kind() {
		case "line_comment", "block_comment", "shebang":
			continue
		case "inner_attribute_item":
			if testAttribute(a.text(item)) {
				return true
			}
		case "attribute_item":
			pending = pending || testAttribute(a.text(item))
		case "use_declaration", "extern_crate_declaration":
			// Imports can be shared by all test functions.
			pending = false
		default:
			if !pending {
				return false
			}
			found, pending = true, false
		}
	}
	return found
}

// testMark accepts #[test], the attribute of an async runtime such as
// #[tokio::test(flavor = "...")], and the configuration of a test build.
var testMark = regexp.MustCompile(`^#(\[(\w+::)*test(\(.*\))?\]|!?\[cfg\(test\)\])$`)

func testAttribute(raw string) bool {
	return testMark.MatchString(strings.Join(strings.Fields(raw), ""))
}
