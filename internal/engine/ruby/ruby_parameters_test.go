package ruby

import (
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/pb"
)

// assertParameters checks the parameters of one function of the analyzed file,
// the names as much as the count: max_parameters_per_method reports the count,
// and a name counted twice is a parameter that does not exist.
func assertParameters(t *testing.T, src string, function string, expected ...string) {
	t.Helper()

	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, src)
	if err != nil {
		t.Fatalf("Could not analyze the source: %v", err)
	}

	fn := findFunction(file, function)
	if fn == nil {
		t.Fatalf("Function %s not found", function)
	}

	got := make([]string, 0, len(fn.Parameters))
	for _, p := range fn.Parameters {
		got = append(got, p.Name)
	}
	if strings.Join(got, ",") != strings.Join(expected, ",") {
		t.Errorf("Expected parameters [%s], got [%s]", strings.Join(expected, ", "), strings.Join(got, ", "))
	}
}

func findFunction(file *pb.File, name string) *pb.StmtFunction {
	candidates := append([]*pb.StmtFunction{}, file.Stmts.StmtFunction...)
	for _, class := range file.Stmts.StmtClass {
		candidates = append(candidates, class.Stmts.StmtFunction...)
	}
	for _, namespace := range file.Stmts.StmtNamespace {
		candidates = append(candidates, namespace.Stmts.StmtFunction...)
		for _, class := range namespace.Stmts.StmtClass {
			candidates = append(candidates, class.Stmts.StmtFunction...)
		}
	}
	for _, candidate := range candidates {
		if candidate.Name != nil && candidate.Name.Short == name {
			return candidate
		}
	}
	return nil
}

func Test_Parameter_Order_Follows_Source(t *testing.T) {
	assertParameters(t, `
def m(a, b = 1, *rest, c, d:, e: 2, **kwargs, &blk)
end
`, "m", "a", "b", "rest", "c", "d", "e", "kwargs", "blk")
}

func Test_Unnamed_Stars_Are_Not_Parameters(t *testing.T) {
	assertParameters(t, `
def m(a, *, b:, &)
end
`, "m", "a", "b")
}
