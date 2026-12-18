package command

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/stretchr/testify/require"
)

func TestDoctorAndOpenConfiguredProject(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	inRepository(t, dir, "init", "-q", "-b", "main")
	writeIn(t, dir, ".ast-metrics.yml", "sources: [src]\nexclude: [/legacy/]\nreports:\n  html: 'build/a #1'\n")
	writeIn(t, dir, "src/file.go", "package example\n")
	writeIn(t, dir, "coverage/lcov.info", "")
	var b bytes.Buffer
	require.NoError(t, Doctor(&b, "", false))
	for _, line := range []string{"No commit", "src", "/legacy/", "coverage/lcov.info", "build/a #1", "--imports"} {
		require.Contains(t, b.String(), line)
	}
	_, err := ReportIndex("", "")
	require.ErrorContains(t, err, "--report-html")
	writeIn(t, dir, "build/a #1/index.html", "<html></html>")
	cwd, err := os.Getwd()
	require.NoError(t, err)
	for _, path := range []string{"", "build/a #1", "build/a #1/index.html"} {
		got, err := ReportIndex(path, "")
		require.NoError(t, err)
		require.Equal(t, filepath.Join(cwd, "build/a #1/index.html"), got)
	}
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "first")
	b.Reset()
	require.NoError(t, Doctor(&b, "", true))
	require.Contains(t, b.String(), "compares with main")
	require.Contains(t, b.String(), "ast-metrics open")
	require.Contains(t, b.String(), "Dependencies across the project")
}

func TestDoctorReportsInvalidSettings(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var b bytes.Buffer
	require.ErrorContains(t, Doctor(&b, "missing.yaml", false), "missing.yaml")
	writeIn(t, dir, "config.yml", "sources: [missing]\n")
	require.ErrorContains(t, Doctor(&b, "config.yml", false), "missing")
	writeIn(t, dir, "config.yml", "exclude: ['[']\n")
	require.ErrorContains(t, Doctor(&b, "config.yml", false), "invalid exclusion")
	_, err := ReportIndex("config.yml", "")
	require.ErrorContains(t, err, "index.html")
}

func TestDoctorListsExternalImportsOnce(t *testing.T) {
	g := &codegraph.Graph{Files: []codegraph.File{{Path: "a.go"}, {Path: "b.go"}}, Libraries: map[string][]string{"a.go": {"fmt", "example.com/lib"}, "b.go": {"example.com/lib"}}, Standard: map[string]bool{"fmt": true}}
	require.Equal(t, []string{`"example.com/lib" in "a.go"`}, externalImports(g))
}

func TestDoctorCustomReportWithoutGit(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeIn(t, dir, "custom.yaml", "reports:\n  html: site\n")
	writeIn(t, dir, "site/index.html", "<html></html>")
	var b bytes.Buffer
	require.NoError(t, Doctor(&b, "custom.yaml", false))
	require.Contains(t, b.String(), "No repository")
	require.Contains(t, b.String(), "same --config")
	require.Contains(t, b.String(), "index.html")
	path, err := ReportIndex("", "custom.yaml")
	require.NoError(t, err)
	require.FileExists(t, path)
}
