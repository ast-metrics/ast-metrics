package mcp

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/stretchr/testify/require"
)

func TestImpactReviewRoundTrip(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		file := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
		require.NoError(t, os.WriteFile(file, []byte(content), 0644))
	}
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "-q")
	write("go.mod", "module example.com/shop\n\ngo 1.22\n")
	write("orders/create.go", "package orders\nimport \"example.com/shop/pay\"\nfunc Create(){pay.Pay()}\n")
	write("pay/pay.go", "package pay\nfunc Pay(){}\n")
	write("pay/pay_test.go", "package pay\nimport \"testing\"\nfunc TestPay(t *testing.T){Pay()}\n")
	git("add", ".")
	git("commit", "-qm", "first")
	cfg := configuration.NewConfiguration()
	require.NoError(t, cfg.SetSourcesToAnalyzePath([]string{dir}))
	server := NewMCPServer("test", cfg, nil)
	call := func(name string, args map[string]any, failed bool) map[string]any {
		t.Helper()
		var result struct {
			IsError bool
			Content []struct{ Text string }
		}
		roundTrip(t, server, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}}, &result)
		require.NotEmpty(t, result.Content)
		require.Equal(t, failed, result.IsError, result.Content[0].Text)
		if failed {
			return nil
		}
		var data map[string]any
		require.NoError(t, json.Unmarshal([]byte(result.Content[0].Text), &data))
		return data
	}
	require.Contains(t, call("get_architecture", map[string]any{}, false), "rules")
	impact := call("get_change_impact", map[string]any{"file": "pay/pay.go", "limit": 1}, false)
	require.Equal(t, false, impact["testsExecuted"])
	require.Contains(t, impact["tests"].(map[string]any)["items"].([]any)[0].(map[string]any)["path"], "pay/pay_test.go")
	// Sources below the root: paths still read from the root, as results write them.
	nested := configuration.NewConfiguration()
	require.NoError(t, nested.SetSourcesToAnalyzePath([]string{filepath.Join(dir, "pay")}))
	whole := server
	server = NewMCPServer("test", nested, nil)
	call("get_change_impact", map[string]any{"file": "pay/pay.go"}, false)
	server = whole
	write("pay/pay.go", "package pay\nimport \"example.com/shop/orders\"\nfunc Pay(){orders.Create()}\n")
	diff := call("get_change_impact", map[string]any{}, false)
	require.Equal(t, float64(1), diff["targets"].(map[string]any)["total"])
	require.Equal(t, float64(1), call("check_architecture_change", map[string]any{}, false)["newCycles"])
	write("pay/pay.go", "package pay\nfunc Pay(){}\n")
	require.Equal(t, float64(0), call("check_architecture_change", map[string]any{}, false)["newCycles"])
	require.Equal(t, float64(0), call("get_change_impact", map[string]any{}, false)["targets"].(map[string]any)["total"])
	for _, args := range []map[string]any{{"file": "../other.go"}, {"file": "pay/pay.go", "base": "HEAD"}, {"base": "--help"}, {"limit": 1.5}} {
		call("get_change_impact", args, true)
	}
}
