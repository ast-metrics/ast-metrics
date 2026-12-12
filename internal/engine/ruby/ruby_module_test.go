package ruby

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
)

func TestParseTreatsModuleAsNamespace(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
module Artifact
  class Entrypoint
    def initialize(c)
      @c = Clearing.new
    end
  end
end
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(file.Errors) > 0 {
		t.Fatalf("parse errors: %v", file.Errors)
	}
	if len(file.Stmts.StmtNamespace) != 1 {
		t.Fatalf("expected 1 namespace, got %d", len(file.Stmts.StmtNamespace))
	}
	ns := file.Stmts.StmtNamespace[0]
	if ns.Name.Short != "Artifact" || ns.Name.Qualified != "Artifact" {
		t.Errorf("namespace = %q/%q, expected Artifact", ns.Name.Short, ns.Name.Qualified)
	}
	if len(ns.Stmts.StmtClass) != 1 {
		t.Fatalf("expected 1 class in the module, got %d", len(ns.Stmts.StmtClass))
	}
	class := ns.Stmts.StmtClass[0]
	if class.Name.Short != "Entrypoint" || class.Name.Qualified != "Artifact::Entrypoint" {
		t.Errorf("class = %q/%q, expected Entrypoint / Artifact::Entrypoint", class.Name.Short, class.Name.Qualified)
	}
	found := false
	for _, d := range engine.GetDependenciesInFile(file) {
		if d.ClassName == "Clearing" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected a dependency on Clearing, got %v", engine.GetDependenciesInFile(file))
	}
}

func TestParseNestsModules(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
module Company
  module Product
    class Util
    end
  end
end
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(file.Stmts.StmtNamespace) != 1 || file.Stmts.StmtNamespace[0].Name.Qualified != "Company" {
		t.Fatalf("expected top-level Company, got %v", file.Stmts.StmtNamespace)
	}
	inner := file.Stmts.StmtNamespace[0].Stmts.StmtNamespace
	if len(inner) != 1 || inner[0].Name.Qualified != "Company::Product" {
		t.Fatalf("expected nested Company::Product, got %v", inner)
	}
	if len(inner[0].Stmts.StmtClass) != 1 || inner[0].Stmts.StmtClass[0].Name.Qualified != "Company::Product::Util" {
		t.Errorf("expected Company::Product::Util, got %v", inner[0].Stmts.StmtClass)
	}
}

const (
	requireKind         = "require"
	requireRelativeKind = "require_relative"
)

func TestParsePutsModuleMethodsOnTheNamespace(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
module Artifact
  def helper
    1
  end
  module Nested
    def inner
      2
    end
  end
end
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(file.Stmts.StmtNamespace) != 1 {
		t.Fatalf("expected 1 namespace, got %d", len(file.Stmts.StmtNamespace))
	}
	ns := file.Stmts.StmtNamespace[0]
	if len(ns.Stmts.StmtFunction) != 1 || ns.Stmts.StmtFunction[0].Name.Short != "helper" || ns.Stmts.StmtFunction[0].Name.Qualified != "Artifact.helper" {
		t.Fatalf("expected Artifact.helper on the module, got %v", ns.Stmts.StmtFunction)
	}
	// the file lists them too, as in every other language, and each counts once
	if len(file.Stmts.StmtFunction) != 2 || len(engine.GetFunctionsInFile(file)) != 2 {
		t.Fatalf("expected the file to hold its 2 methods once, got %v", file.Stmts.StmtFunction)
	}
	inner := ns.Stmts.StmtNamespace
	if len(inner) != 1 || len(inner[0].Stmts.StmtFunction) != 1 || inner[0].Stmts.StmtFunction[0].Name.Qualified != "Artifact::Nested.inner" {
		t.Fatalf("expected Artifact::Nested.inner on the inner module, got %v", inner)
	}
}

func TestModuleInsideClassIsNamespace(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
class Outer
  module Inner
    Clearing
    def helper
      1
    end
  end
end
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(file.Stmts.StmtClass) != 1 || file.Stmts.StmtClass[0].Name.Qualified != "Outer" {
		t.Fatalf("expected class Outer on file, got %v", file.Stmts.StmtClass)
	}
	outer := file.Stmts.StmtClass[0]
	if len(outer.Stmts.StmtFunction) != 0 {
		t.Fatalf("Inner.helper must leave Outer, got %v", outer.Stmts.StmtFunction)
	}
	found := false
	for _, n := range file.Stmts.StmtNamespace {
		if n != nil && n.Name != nil && n.Name.Qualified == "Outer::Inner" {
			found = true
			if len(n.Stmts.StmtFunction) != 1 || n.Stmts.StmtFunction[0].Name.Qualified != "Outer::Inner.helper" {
				t.Fatalf("expected Outer::Inner.helper, got %v", n.Stmts.StmtFunction)
			}
			okDep := false
			for _, d := range n.Stmts.StmtExternalDependencies {
				if d.ClassName == "Clearing" && d.From == "Outer::Inner" {
					okDep = true
				}
			}
			if !okDep {
				t.Fatalf("expected Clearing From=Outer::Inner, got %v", n.Stmts.StmtExternalDependencies)
			}
		}
	}
	if !found {
		t.Fatalf("expected namespace Outer::Inner, got %v", file.Stmts.StmtNamespace)
	}
}

func TestSingletonClassDoesNotFabricateEmptyClass(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
class Foo
  class << self
    def bar
      1
    end
  end
end
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(file.Stmts.StmtClass) != 1 {
		t.Fatalf("expected 1 class, got %d (%v)", len(file.Stmts.StmtClass), file.Stmts.StmtClass)
	}
	foo := file.Stmts.StmtClass[0]
	if foo.Name.Short != "Foo" {
		t.Fatalf("expected Foo, got %q", foo.Name.Short)
	}
	for _, c := range foo.Stmts.StmtClass {
		if c != nil && (c.Name == nil || c.Name.Short == "") {
			t.Fatalf("fabricated empty class under Foo: %v", c)
		}
	}
}

func TestRequireKindIsNotFrom(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "require \"json\"\nrequire_relative \"./helper\"\n")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(file.Stmts.StmtExternalDependencies) != 2 {
		t.Fatalf("expected 2 requires, got %d (%v)", len(file.Stmts.StmtExternalDependencies), file.Stmts.StmtExternalDependencies)
	}
	for _, dep := range file.Stmts.StmtExternalDependencies {
		if dep.From != "" || dep.ClassName != "" {
			t.Errorf("require must leave From and ClassName empty, got From=%q ClassName=%q", dep.From, dep.ClassName)
		}
		if dep.FunctionName != requireKind && dep.FunctionName != requireRelativeKind {
			t.Errorf("unexpected require kind %q", dep.FunctionName)
		}
	}
}
