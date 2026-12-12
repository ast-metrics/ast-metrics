package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/cpp"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func inRepository(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}

func writeIn(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// A point of the trends is the code of its own commit: not nothing because the
// revision lies under .git, not today's code because an engine remembers the
// files it found.
func TestAPastRevisionIsMeasuredOnItsOwnFiles(t *testing.T) {
	for _, excludes := range map[string][]string{
		"default patterns":       configuration.NewConfiguration().ExcludePatterns,
		"patterns without /.git": {"/vendor/"},
	} {
		dir := t.TempDir()
		inRepository(t, dir, "init", "-q", "-b", "main")
		writeIn(t, dir, "src/a.cpp", "int a() { return 1; }\n")
		writeIn(t, dir, "src/a.go", "package src\n\nfunc A() int { return 1 }\n")
		writeIn(t, dir, "vendor/v.go", "package vendor\n\nfunc V() int { return 1 }\n")
		inRepository(t, dir, "add", "-A")
		inRepository(t, dir, "commit", "-qm", "first")
		writeIn(t, dir, "src/b.cpp", "int b() { return 1; }\nint c() { return 1; }\n")
		inRepository(t, dir, "add", "-A")
		inRepository(t, dir, "commit", "-qm", "second")

		config := configuration.NewConfiguration()
		config.ExcludePatterns = excludes
		require.NoError(t, config.SetSourcesToAnalyzePath([]string{dir}))
		v := &AnalyzeCommand{Configuration: config, runners: []engine.Engine{&cpp.CppRunner{}, &golang.GolangRunner{}}}

		today, err := engine.ParseFiles(config, v.runners)
		require.NoError(t, err)
		require.Len(t, today, 3)

		r, err := repo.Open(dir)
		require.NoError(t, err)
		for revision, want := range map[string]struct{ files, methods int }{"HEAD~1": {2, 2}, "HEAD": {3, 4}} {
			sha, err := r.Resolve(revision)
			require.NoError(t, err)
			then, err := r.Layout(sha, "history-0")
			require.NoError(t, err)
			measure, err := v.measure(then)
			require.NoError(t, err)
			assert.Equal(t, want.files, measure.Files, "files of %s", revision)
			assert.Equal(t, want.methods, measure.Methods, "methods of %s", revision)
		}
	}
}
