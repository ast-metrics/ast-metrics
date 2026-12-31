package rattle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

func parse(t *testing.T, src string) *pb.File {
	t.Helper()
	p := filepath.Join(t.TempDir(), "lib.rt")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := RattleRunner{}.Parse(p)
	if err != nil {
		t.Fatal(err)
	}
	analyzer.AnalyzeFile(f)
	return f
}

const bare = `pub fn clamp(x: usize, max: usize) -> usize
{
    if x > max && max > 0 {
        return max;
    }
    x
}
`

const proved = `pub fn clamp(x: usize, max: usize) -> usize
    requires { 0 < max }
    ensures { (result ≡ x) ⊎ (result ≡ max) }
{
    if x > max && max > 0 {
        return max;
    }
    x
}
`

// A contract states what a function does. It must not make it look more complex.
func TestContractsDoNotChangeComplexityNorLogicalLines(t *testing.T) {
	a, b := engine.GetFunctionsInFile(parse(t, bare)), engine.GetFunctionsInFile(parse(t, proved))
	if len(a) != 1 || len(b) != 1 {
		t.Fatalf("expected one function each, got %d and %d", len(a), len(b))
	}
	if got, want := b[0].Name.Short, "clamp"; got != want {
		t.Errorf("name: got %q, want %q", got, want)
	}
	ca, cb := a[0].Stmts.Analyze.Complexity.GetCyclomatic(), b[0].Stmts.Analyze.Complexity.GetCyclomatic()
	if ca != 3 || cb != ca {
		t.Errorf("cyclomatic: bare %d, proved %d, want 3 for both", ca, cb)
	}
	la, lb := a[0].LinesOfCode.GetLogicalLinesOfCode(), b[0].LinesOfCode.GetLogicalLinesOfCode()
	if la == 0 || la != lb {
		t.Errorf("lloc: bare %d, proved %d", la, lb)
	}
	if got := parse(t, proved).ProgrammingLanguage; got != "Rattle" {
		t.Errorf("language: got %q", got)
	}
}
