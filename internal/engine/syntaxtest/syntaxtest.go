// Package syntaxtest holds the harness behind the modern syntax tests of every
// language. A grammar is pinned to a version, languages are not: the day a
// project uses a construct the pinned grammar cannot read, the error node
// swallows the declarations around it and the file silently loses the metrics
// it should have reported. One case per language feature says what the grammar
// must read, and the day an upgraded grammar reads one more, the case that
// documented the gap fails and asks to be updated.
package syntaxtest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Case is one language feature: the smallest source that uses it, and the
// declarations the file still holds once it is read.
//
// Classes and Functions are short names, in declaration order, because the
// qualified name of a declaration depends on the path of the file in half of
// the languages, and these sources live in a temporary file.
type Case struct {
	Name      string
	Code      string
	Classes   []string
	Functions []string
	// Gap tells why the pinned grammar cannot read the construct yet. The
	// case then asserts the gap is still there, and nothing of what the file
	// declares, so that an upgraded grammar makes it fail.
	Gap string
}

// Run reads every case twice: with the bare grammar, which says whether the
// syntax is understood, then with the runner, which says whether what the file
// declares survives the reading.
func Run(t *testing.T, runner engine.Engine, grammar *sitter.Language, cases []Case) {
	t.Helper()

	parser := sitter.NewParser()
	if err := parser.SetLanguage(grammar); err != nil {
		t.Fatalf("cannot load the grammar: %v", err)
	}
	t.Cleanup(parser.Close)

	var gaps []string
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			tree := parser.Parse([]byte(c.Code), nil)
			if tree == nil {
				t.Fatal("tree-sitter parsed no tree")
			}
			t.Cleanup(tree.Close)
			root := tree.RootNode()

			if c.Gap != "" {
				if !hasError(root) {
					t.Fatalf("the grammar now reads this syntax (%s): drop the Gap and write what the file declares", c.Gap)
				}
				gaps = append(gaps, c.Name)
				return
			}
			if hasError(root) {
				t.Fatalf("the grammar cannot read this syntax: %s", firstError(root, []byte(c.Code)))
			}

			file, err := engine.CreateTestFileWithCode(runner, c.Code)
			if err != nil {
				t.Fatalf("cannot parse the file: %v", err)
			}
			if len(file.Errors) > 0 {
				t.Fatalf("the runner reported %v", file.Errors)
			}
			assertNames(t, "classes", c.Classes, classNames(file))
			assertNames(t, "functions", c.Functions, functionNames(file))
		})
	}
	if len(gaps) > 0 {
		t.Logf("syntax the pinned grammar still cannot read (%d): %s", len(gaps), strings.Join(gaps, ", "))
	}
}

func assertNames(t *testing.T, kind string, want, got []string) {
	t.Helper()
	if !slices.Equal(want, got) {
		t.Errorf("%s read: [%s], expected [%s]", kind, strings.Join(got, ", "), strings.Join(want, ", "))
	}
}

func classNames(file *pb.File) []string {
	var names []string
	for _, class := range engine.GetClassesInFile(file) {
		if class.Name != nil {
			names = append(names, class.Name.Short)
		}
	}
	return names
}

func functionNames(file *pb.File) []string {
	var names []string
	for _, function := range engine.GetFunctionsInFile(file) {
		if function.Name != nil {
			names = append(names, function.Name.Short)
		}
	}
	return names
}

// hasError is true when the tree holds an error node or misses a token the
// grammar expected. Either one means a part of the file was not read.
func hasError(node *sitter.Node) bool {
	return node != nil && (node.HasError() || node.IsMissing())
}

// firstError spells the first node the grammar could not read, with the source
// it covers, so that a failure says which construct broke rather than that one
// did.
func firstError(node *sitter.Node, src []byte) string {
	if node == nil {
		return "unknown"
	}
	if node.IsError() || node.IsMissing() {
		return describe(node, src)
	}
	for i := uint(0); i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.HasError() {
			return firstError(child, src)
		}
	}
	return describe(node, src)
}

func describe(node *sitter.Node, src []byte) string {
	point := node.StartPosition()
	kind := node.Kind()
	if node.IsMissing() {
		kind = "missing " + kind
	}
	text := ""
	if end := node.EndByte(); end <= uint(len(src)) {
		text = strings.TrimSpace(string(src[node.StartByte():end]))
	}
	if len(text) > 80 {
		text = strings.ToValidUTF8(text[:80], "") + "..."
	}
	return fmt.Sprintf("line %d: %s on %q", point.Row+1, kind, text)
}
