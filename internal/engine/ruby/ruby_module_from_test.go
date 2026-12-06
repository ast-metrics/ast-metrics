package ruby

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
)

func TestModuleLevelConstantKeepsFrom(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, `
module Artifact
  Clearing
  class Entrypoint
  end
end
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Stmts.StmtNamespace) != 1 {
		t.Fatalf("expected 1 namespace, got %d", len(file.Stmts.StmtNamespace))
	}
	ns := file.Stmts.StmtNamespace[0]
	found := false
	for _, d := range ns.Stmts.StmtExternalDependencies {
		if d.ClassName == "Clearing" && d.From == "Artifact" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected Clearing with From=Artifact on the module, got %v", ns.Stmts.StmtExternalDependencies)
	}
	for _, d := range file.Stmts.StmtExternalDependencies {
		if d.ClassName == "Clearing" && d.From == "" {
			t.Fatalf("empty-From Clearing must leave file.Stmts")
		}
	}
}
