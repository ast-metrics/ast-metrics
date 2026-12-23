package command

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/stretchr/testify/require"
)

func TestImpactExplainsPackageImports(t *testing.T) {
	root := t.TempDir()
	writeIn(t, root, "go.mod", "module example.com/shop\n\ngo 1.22\n")
	writeIn(t, root, "main.go", "package main\nimport _ \"example.com/shop/drivers\"\nfunc main(){}\n")
	writeIn(t, root, "drivers/postgres.go", "package drivers\nfunc init(){}\n")
	writeIn(t, root, "drivers/sqlite.go", "package drivers\nfunc init(){}\n")
	cmd := ImpactCommand{Root: root, Files: []string{"drivers/postgres.go"}, Format: "text"}
	var out bytes.Buffer
	require.NoError(t, cmd.Execute(&out))
	require.Contains(t, out.String(), "main.go (possible match via Go package)")
	cmd.Explain = true
	out.Reset()
	require.NoError(t, cmd.Execute(&out))
	require.Contains(t, out.String(), "main.go → drivers/postgres.go")
	require.Contains(t, out.String(), "main.go imports package drivers. The exact file is uncertain.")
	inRepository(t, root, "init", "-q", "-b", "main")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "first")
	cmd.Files = nil
	require.NoError(t, os.Remove(filepath.Join(root, "drivers/postgres.go")))
	for range 2 {
		got := readImpact(t, cmd)
		require.Len(t, got.Direct, 1)
		require.Equal(t, "base", got.Direct[0].Snapshot)
		require.Equal(t, []architecture.PackageImport{{From: "main.go", Directory: "drivers"}}, got.Direct[0].PackageImports)
	}
}
