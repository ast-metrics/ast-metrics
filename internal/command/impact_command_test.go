package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/stretchr/testify/require"
)

func impactProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeIn(t, root, "go.mod", "module example.com/shop\n\ngo 1.22\n")
	writeIn(t, root, "store/get.go", "package store\nfunc Get() int {return 1}\n")
	writeIn(t, root, "api/show.go", "package api\nimport \"example.com/shop/store\"\nfunc Show() int {return store.Get()}\n")
	writeIn(t, root, "web/render.go", "package web\nimport \"example.com/shop/api\"\nfunc Render() int {return api.Show()}\n")
	writeIn(t, root, "api/show_test.go", "package api\nimport \"testing\"\nfunc TestShow(t *testing.T){ Show() }\n")
	return root
}

func readImpact(t *testing.T, c ImpactCommand) architecture.Impact {
	t.Helper()
	var buf bytes.Buffer
	c.Format = "json"
	require.NoError(t, c.Execute(&buf))
	var result architecture.Impact
	require.NoError(t, json.Unmarshal(buf.Bytes(), &result))
	return result
}

func TestImpactExplicitFiles(t *testing.T) {
	root := impactProject(t)
	cmd := ImpactCommand{Root: root, Files: []string{"store/get.go"}, Format: "text", Limit: 1}
	got := readImpact(t, cmd)
	require.Len(t, got.Direct, 1)
	require.Equal(t, "api/show.go", got.Direct[0].File)
	require.Len(t, got.Indirect, 1)
	require.Equal(t, []string{"web/render.go", "api/show.go", "store/get.go"}, got.Indirect[0].Path)
	require.Len(t, got.Tests, 1)
	require.Equal(t, []string{"api/show_test.go", "api/show.go", "store/get.go"}, got.Tests[0].Path)
	var buf bytes.Buffer
	require.NoError(t, cmd.Execute(&buf))
	require.Contains(t, buf.String(), "Tests to run (1)")
	require.NotContains(t, buf.String(), " → ")
	require.Contains(t, buf.String(), "--explain")
	cmd.Explain = true
	buf.Reset()
	require.NoError(t, cmd.Execute(&buf))
	require.Contains(t, buf.String(), "api/show_test.go → api/show.go → store/get.go")
	cmd.Base = "HEAD"
	require.ErrorContains(t, cmd.Execute(&buf), "--base")
	cmd.Base = ""
	cmd.Files = []string{"unknown.go"}
	require.ErrorContains(t, cmd.Execute(&buf), "unknown.go")
	cmd.Files = []string{"../outside.go"}
	require.ErrorContains(t, cmd.Execute(&buf), "outside project")
}

func TestImpactGitChanges(t *testing.T) {
	root := impactProject(t)
	inRepository(t, root, "init", "-q", "-b", "main")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "first")
	cmd := ImpactCommand{Root: root, Format: "text", Limit: 1}
	clean := readImpact(t, cmd)
	require.NotEmpty(t, clean.Base)
	require.Equal(t, []string{}, clean.Targets)
	require.Equal(t, []architecture.ImpactPath{}, clean.Direct)
	inRepository(t, root, "mv", "store/get.go", "store/read.go")
	renamed := readImpact(t, cmd)
	require.Equal(t, []string{"store/get.go", "store/read.go"}, renamed.Targets)
	require.Len(t, renamed.Direct, 1)
	require.Equal(t, "working", renamed.Direct[0].Snapshot)
	var buf bytes.Buffer
	require.NoError(t, cmd.Execute(&buf))
	require.Contains(t, buf.String(), "1 more")
	inRepository(t, root, "commit", "-qm", "rename")
	require.NoError(t, os.Remove(filepath.Join(root, "store/read.go")))
	writeIn(t, root, "notes.txt", "hello")
	writeIn(t, root, "new.go", "package shop\n")
	deleted := readImpact(t, cmd)
	require.Equal(t, []string{"new.go", "store/read.go"}, deleted.Targets)
	require.Equal(t, []string{"notes.txt"}, deleted.Skipped)
	require.Len(t, deleted.Direct, 1)
	require.Equal(t, "base", deleted.Direct[0].Snapshot)
	require.Len(t, deleted.Tests, 1)
	cmd.Base = "HEAD~1"
	original := readImpact(t, cmd)
	require.Equal(t, clean.Base, original.Base)
	require.Equal(t, []string{"new.go", "store/get.go"}, original.Targets)
}

func TestImpactGuidance(t *testing.T) {
	cmd := ImpactCommand{Limit: 1}
	var r architecture.Impact
	require.Contains(t, cmd.text(&r), "--base main")
	r.Skipped = []string{"README.md", "notes.txt"}
	text := cmd.text(&r)
	require.Contains(t, text, "None of the changed files")
	require.NotContains(t, text, "No changes")
	r.Targets = []string{"store.go"}
	require.Contains(t, cmd.text(&r), "No other files")
	r.Direct = []architecture.ImpactPath{{File: "a.go", Snapshot: "base"}, {File: "b.go"}}
	text = cmd.text(&r)
	require.Contains(t, text, "dependency found before the change")
	require.Contains(t, text, "No related tests")
	require.Equal(t, 1, strings.Count(text, "--limit 0"))
	require.NotContains(t, text, "b.go")
}

func TestImpactTestsOnly(t *testing.T) {
	root := impactProject(t)
	t.Chdir(root)
	cmd := ImpactCommand{Root: ".", Format: "text", Files: []string{"store/get.go"}, TestsOnly: true}
	var buf bytes.Buffer
	require.NoError(t, cmd.Execute(&buf))
	require.Contains(t, buf.String(), "go test ./api")
	require.Contains(t, buf.String(), "api/show_test.go")
	require.NotContains(t, buf.String(), "web/render.go")
	require.NotContains(t, buf.String(), "Files that depend")
	cmd.Format = "json"
	require.ErrorContains(t, cmd.Execute(&buf), "--tests-only")
}

func TestGoTestSuggestionUsesOnlyLocalPackages(t *testing.T) {
	root := impactProject(t)
	t.Chdir(root)
	cwd, err := os.Getwd()
	require.NoError(t, err)
	tests := []architecture.ImpactPath{{File: "api/show_test.go"}, {File: "api/list_test.go"}, {File: "root_test.go"}}
	require.Equal(t, "go test ./api .", goTestCommand(cwd, tests))
	var many []architecture.ImpactPath
	for _, dir := range strings.Split("abcdefg", "") {
		many = append(many, architecture.ImpactPath{File: dir + "/x_test.go"})
	}
	require.Equal(t, "go test ./...", goTestCommand(cwd, many))
	writeIn(t, root, "other/go.mod", "module other")
	for _, file := range []string{"a;echo/test_test.go", "../other/file_test.go", "other/file_test.go", "a/.../x_test.go", "api/test.py"} {
		require.Empty(t, goTestCommand(cwd, []architecture.ImpactPath{{File: file}}))
	}
}

func TestImpactListsTestsBeforeSources(t *testing.T) {
	r := architecture.Impact{Targets: []string{"a.go", "b.go"}, Tests: []architecture.ImpactPath{{File: "check_test.go"}}}
	cmd := ImpactCommand{Limit: 1}
	out := cmd.text(&r)
	require.Contains(t, out, "a.go")
	require.Less(t, strings.Index(out, "check_test.go"), strings.Index(out, "a.go"))
	cmd.TestsOnly = true
	out = cmd.text(&r)
	require.NotContains(t, out, "a.go")
	require.NotContains(t, out, "--limit 0")
}
