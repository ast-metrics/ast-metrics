package command

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/stretchr/testify/require"
)

func TestImpactTypeScriptExports(t *testing.T) {
	root := t.TempDir()
	writeIn(t, root, "store.ts", "export interface Store { read():number }\nexport function load() {}\nfunction privateFn() {}\n")
	writeIn(t, root, "view.tsx", "export default function View(){return <p/>}\n")
	inRepository(t, root, "init", "-q", "-b", "main")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "first")
	cmd := ImpactCommand{Root: root, Format: "text", Files: []string{"store.ts", "view.tsx"}}
	got := readImpact(t, cmd)
	require.Len(t, got.TypeScriptExports, 3)
	require.Equal(t, "default", got.TypeScriptExports[2].Name)
	require.Empty(t, got.GoExports)
	cmd.Files = nil
	writeIn(t, root, "store.ts", "export interface Store { read():string }\nexport type Key = string\n")
	writeIn(t, root, "view.tsx", "export default function View(){return <strong/>}\n")
	writeIn(t, root, "view.test.tsx", "export function helper() {}\n")
	got = readImpact(t, cmd)
	require.Equal(t, []architecture.Export{
		{Name: "Store", Kind: "interface", File: "store.ts", Line: 1, Change: "changed"},
		{Name: "Key", Kind: "type", File: "store.ts", Line: 2, Change: "added"},
		{Name: "load", Kind: "function", File: "store.ts", Line: 2, Change: "removed"},
	}, got.TypeScriptExports)
	require.Empty(t, got.TypeScriptExportsSkipped)
	var out bytes.Buffer
	cmd.Limit = 1
	require.NoError(t, cmd.Execute(&out))
	require.Contains(t, out.String(), "Changes to exported TypeScript declarations (3)")
	require.Contains(t, out.String(), "Changed interface Store  store.ts:1")
	require.Contains(t, out.String(), "… 2 more")
	cmd.TestsOnly = true
	out.Reset()
	require.NoError(t, cmd.Execute(&out))
	require.NotContains(t, out.String(), "declarations")
	cmd.TestsOnly = false
	writeIn(t, root, "store.ts", "export interface Store {")
	require.NoError(t, os.Remove(filepath.Join(root, "view.tsx")))
	got = readImpact(t, cmd)
	require.Equal(t, []string{"store.ts"}, got.TypeScriptExportsSkipped)
	require.Equal(t, []architecture.Export{{Name: "default", Kind: "function", File: "view.tsx", Line: 1, Change: "removed"}}, got.TypeScriptExports)
}
