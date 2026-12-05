package ruby

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
)

// A Ruby module is the namespace of the file. Classes nested in it keep the
// module in their qualified name, the way PHP classes keep their namespace.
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
	for _, d := range file.Stmts.StmtExternalDependencies {
		if d.ClassName == "Clearing" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected a dependency on Clearing, got %v", file.Stmts.StmtExternalDependencies)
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

// require / require_relative name a file. Their kind is not From: From is the
// enclosing scope everywhere else, and a From of "require" would become a
// package node on the architecture graph.
func TestRequireKindIsNotFrom(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "require \"json\"\nrequire_relative \"./helper\"\n")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(file.Stmts.StmtExternalDependencies) != 2 {
		t.Fatalf("expected 2 requires, got %d", len(file.Stmts.StmtExternalDependencies))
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
