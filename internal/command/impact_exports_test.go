package command

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/stretchr/testify/require"
)

func TestImpactGoDeclarations(t *testing.T) {
	root := impactProject(t)
	writeIn(t, root, "store/api.go", `package store
type Reader interface { Read() int }
func Drop() {}
func (r *Box[T]) Send(value T) {}
type Box[T any] struct {}
func private() {}
func (s *hidden) Public() {}
`)
	cmd := ImpactCommand{Root: root, Format: "text", Files: []string{"store/api.go"}}
	want := []architecture.GoExport{
		{Name: "Reader", Kind: "interface", File: "store/api.go", Line: 2},
		{Name: "Drop", Kind: "function", File: "store/api.go", Line: 3},
		{Name: "Box.Send", Kind: "method", File: "store/api.go", Line: 4},
	}
	require.Equal(t, want, readImpact(t, cmd).GoExports)
	inRepository(t, root, "init", "-q", "-b", "main")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "initial")
	cmd.Files = nil
	writeIn(t, root, "store/api.go", `package store
type Reader interface { Read() string }
func (other *Box[T]) Send(value T) { println(value) }
type Box[T any] struct {}
`)
	writeIn(t, root, "store/get.go", "package store\n// Changed body\nfunc Get() int {return 2}\n")
	writeIn(t, root, "store/new.go", "package store\nfunc Save() {}\n")
	writeIn(t, root, "store/new_test.go", "package store\nfunc TestSave() {}\n")
	want[0].Change = "changed"
	want[1].Change = "removed"
	want[2] = architecture.GoExport{Name: "Save", Kind: "function", File: "store/new.go", Line: 2, Change: "added"}
	require.Equal(t, want, readImpact(t, cmd).GoExports)
	var out bytes.Buffer
	require.NoError(t, cmd.Execute(&out))
	require.Contains(t, out.String(), "Changed interface Reader  store/api.go:2")
	require.Contains(t, out.String(), "Removed function Drop  store/api.go:3 in base")
	require.Contains(t, out.String(), "Added function Save  store/new.go:2")
	cmd.Limit = 1
	require.Contains(t, cmd.text(&architecture.Impact{GoExports: want}), "… 2 more")
	cmd.TestsOnly = true
	out.Reset()
	require.NoError(t, cmd.Execute(&out))
	require.NotContains(t, out.String(), "declarations")
}

func TestImpactGoMovesAndInvalidFiles(t *testing.T) {
	root := impactProject(t)
	inRepository(t, root, "init", "-q", "-b", "main")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "initial")
	cmd := ImpactCommand{Root: root, Format: "text"}
	inRepository(t, root, "mv", "store/get.go", "store/moved.go")
	got := readImpact(t, cmd)
	require.Empty(t, got.GoExports)
	require.Empty(t, got.GoExportsSkipped)
	writeIn(t, root, "store/moved.go", "package store\nfunc Get(\n")
	got = readImpact(t, cmd)
	require.Empty(t, got.GoExports)
	require.Equal(t, []string{"store"}, got.GoExportsSkipped)
	require.NoError(t, os.Remove(filepath.Join(root, "store/moved.go")))
	got = readImpact(t, cmd)
	require.Equal(t, []architecture.GoExport{{Name: "Get", Kind: "function", File: "store/get.go", Line: 2, Change: "removed"}}, got.GoExports)
}
