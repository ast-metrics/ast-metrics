package command

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestArchitectureExports(t *testing.T) {
	root := t.TempDir()
	writeIn(t, root, "go.mod", "module example.com/shop\n\ngo 1.22\n")
	writeIn(t, root, "api/show.go", "package api\nimport \"example.com/shop/store\"\nfunc Get()int{return store.Load()}\n")
	writeIn(t, root, "store/load.go", "package store\nfunc Load()int{return 1}\n")
	for _, format := range []string{"svg", "mermaid", "html", "json", "text"} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer
			cmd := NewArchitectureCommand(root, &out)
			cmd.Format = format
			require.NoError(t, cmd.Execute())
			content := out.String()
			switch format {
			case "svg":
				var svg struct {
					XMLName xml.Name
					Style   string `xml:"style"`
				}
				require.NoError(t, xml.Unmarshal(out.Bytes(), &svg))
				require.Equal(t, "svg", svg.XMLName.Local)
				require.Contains(t, svg.Style, ".archi")
				require.Contains(t, content, "api → store")
			case "mermaid":
				require.Contains(t, content, "flowchart TD\n")
				require.Contains(t, content, " --> ")
				require.NotContains(t, content, "```")
			case "html":
				require.Contains(t, content, "<!doctype html>")
				require.Contains(t, content, "<script id=\"data\"")
			case "json":
				require.True(t, json.Valid(out.Bytes()))
			default:
				require.NotEmpty(t, content)
			}
			out.Reset()
			cmd.Format = ""
			ext := map[string]string{"text": "txt", "mermaid": "mmd"}[format]
			if ext == "" {
				ext = format
			}
			cmd.Output = filepath.Join(t.TempDir(), "map."+ext)
			require.NoError(t, cmd.Execute())
			got, err := os.ReadFile(cmd.Output)
			require.NoError(t, err)
			require.Equal(t, content, string(got))
			require.Contains(t, out.String(), "Saved ")
		})
	}
}

func TestArchitectureInvalidExportPreservesPreviousFile(t *testing.T) {
	dir := t.TempDir()
	writeIn(t, dir, "map.svg", "previous")
	cmd := NewArchitectureCommand(dir, &bytes.Buffer{})
	cmd.Output = filepath.Join(dir, "map.svg")
	cmd.Since = "HEAD"
	require.ErrorContains(t, cmd.Execute(), "Remove --since")
	cmd.Since = ""
	require.ErrorContains(t, cmd.Execute(), "no source file")
	data, err := os.ReadFile(cmd.Output)
	require.NoError(t, err)
	require.Equal(t, "previous", string(data))
	cmd.Output = "unknown.ext"
	require.ErrorContains(t, cmd.Execute(), "--format")
	cmd.Output = ""
	cmd.Strict = true
	require.ErrorContains(t, cmd.Execute(), "--since")
}

func TestArchitectureStrictStillWritesReports(t *testing.T) {
	dir := t.TempDir()
	inRepository(t, dir, "init", "-q", "-b", "main")
	writeIn(t, dir, "go.mod", "module example.com/shop\n")
	writeIn(t, dir, "orders/create.go", "package orders\nimport \"example.com/shop/payment\"\nfunc Create(){ payment.Pay() }\n")
	writeIn(t, dir, "payment/pay.go", "package payment\nfunc Pay() {}\n")
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "initial")
	writeIn(t, dir, "payment/pay.go", "package payment\nimport \"example.com/shop/orders\"\nfunc Pay(){ orders.Create() }\n")
	cmd := NewArchitectureCommand(dir, &bytes.Buffer{})
	cmd.Since = "HEAD"
	cmd.Strict = true
	cmd.Output = filepath.Join(t.TempDir(), "change.json")
	require.ErrorIs(t, cmd.Execute(), ErrArchitectureBroke)
	content, err := os.ReadFile(cmd.Output)
	require.NoError(t, err)
	require.True(t, json.Valid(content))
	cmd.Output = filepath.Join(t.TempDir(), "change.html")
	require.ErrorIs(t, cmd.Execute(), ErrArchitectureBroke)
	content, err = os.ReadFile(cmd.Output)
	require.NoError(t, err)
	require.Contains(t, string(content), "New cycle")
	require.Contains(t, string(content), "payment/pay.go")
	cmd.Output = filepath.Join(t.TempDir(), "change.md")
	require.ErrorIs(t, cmd.Execute(), ErrArchitectureBroke)
	content, err = os.ReadFile(cmd.Output)
	require.NoError(t, err)
	require.Contains(t, string(content), "payment → orders → payment")
	require.Contains(t, string(content), "payment/pay.go")
	require.Contains(t, string(content), "Now ` payment/pay.go ` → ` orders `")
}

func TestArchitectureMarkdown(t *testing.T) {
	var out bytes.Buffer
	cmd := NewArchitectureCommand(t.TempDir(), &out)
	cmd.Format = "markdown"
	require.ErrorContains(t, cmd.Execute(), "--since")
}
