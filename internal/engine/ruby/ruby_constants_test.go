package ruby

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
)

// Constant paths keep their qualifier on the class, its superclass, and the
// dependencies they produce. A bare ClassNode name would drop Foo:: from
// class Foo::Bar < Baz::Qux.
func TestParseKeepsConstantPathQualifiers(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
class Foo::Bar < Baz::Qux
  def m
    Foo::Bar
  end
end
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(file.Errors) > 0 {
		t.Fatalf("parse errors: %v", file.Errors)
	}
	if len(file.Stmts.StmtClass) != 1 {
		t.Fatalf("expected 1 class, got %d", len(file.Stmts.StmtClass))
	}
	c := file.Stmts.StmtClass[0]
	if c.Name.Short != "Bar" || c.Name.Qualified != "Foo::Bar" {
		t.Errorf("class = %q/%q, expected Bar / Foo::Bar", c.Name.Short, c.Name.Qualified)
	}
	if len(c.Extends) != 1 || c.Extends[0].Short != "Qux" || c.Extends[0].Qualified != "Baz::Qux" {
		t.Errorf("extends = %v, expected Qux / Baz::Qux", c.Extends)
	}
	deps := map[string]bool{}
	for _, d := range file.Stmts.StmtExternalDependencies {
		full := d.ClassName
		if d.Namespace != "" {
			full = d.Namespace + "::" + d.ClassName
		}
		deps[full] = true
	}
	for _, expected := range []string{"Baz::Qux", "Foo::Bar"} {
		if !deps[expected] {
			t.Errorf("expected a dependency on %q, got %v", expected, deps)
		}
	}
}
