package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/ast-metrics/ast-metrics/internal/review"
	"github.com/stretchr/testify/require"
)

func TestCompareWithLeavesTheProjectAloneAndSeesModifiedFiles(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		require.NoError(t, err, args)
		return strings.TrimSpace(string(out))
	}
	inRepository(t, dir, "init", "-q", "-b", "main")
	writeIn(t, dir, "src/changed.go", "package src\n\nfunc A(n int) int { return n }\n")
	writeIn(t, dir, "src/same.go", "package src\n\nfunc B() {}\n")
	writeIn(t, dir, "other/out.go", "package other\n\nfunc O() {}\n")
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "base")
	inRepository(t, dir, "checkout", "-q", "--detach")
	writeIn(t, dir, "src/kept.go", "package src\n\nfunc K() {}\n")
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "work")
	// What is not committed stood in the way of a checkout.
	writeIn(t, dir, "src/changed.go", "package src\n\nfunc A(n int) int {\n\tif n > 1 {\n\t\treturn 2\n\t}\n\treturn n\n}\n")
	head, status := git("rev-parse", "HEAD"), git("status", "--porcelain")

	compare := func(source, ref string) (map[string]string, error) {
		config := configuration.NewConfiguration()
		require.NoError(t, config.SetSourcesToAnalyzePath([]string{filepath.Join(dir, source)}))
		config.CompareWith = ref
		command := NewAnalyzeCommand(config, nil, []engine.Engine{&golang.GolangRunner{}}, false)
		parsed, err := command.ExecuteRunnerAnalysis(config)
		require.NoError(t, err)
		current := analyzer.AnalyzeFiles(parsed, nil)
		command.gitSummaries = analyzer.NewGitAnalyzer().Start(current)
		review.FillChecksums(current)
		before, err := command.filesToCompareWith(current)
		if err != nil {
			return nil, err
		}
		aggregator := analyzer.NewAggregator(current, command.gitSummaries)
		aggregator.WithComparaison(before, ref)
		changes := map[string]string{}
		for _, change := range aggregator.Aggregates().Combined.Comparaison.ChangedFiles {
			changes[filepath.Base(change.Path)] = change.Status
		}
		return changes, nil
	}
	want := map[string]string{"changed.go": analyzer.MODIFIED, "kept.go": analyzer.ADDED}
	for _, source := range []string{"src", "."} {
		changes, err := compare(source, "main")
		require.NoError(t, err)
		require.Equal(t, want, changes, source)
	}
	_, err = compare("src", "nowhere")
	require.ErrorContains(t, err, `cannot find "nowhere"`)

	require.Equal(t, head, git("rev-parse", "HEAD"))
	require.Equal(t, status, git("status", "--porcelain"))
	require.Len(t, strings.Split(git("worktree", "list"), "\n"), 1)

	// A source the revision did not have: everything in it is new.
	writeIn(t, dir, "fresh/new.go", "package fresh\n\nfunc N() {}\n")
	changes, err := compare("fresh", "main")
	require.NoError(t, err)
	require.Equal(t, map[string]string{"new.go": analyzer.ADDED}, changes)

	// Sources that hold a repository, next to files git does not know.
	outer := t.TempDir()
	require.NoError(t, os.Rename(dir, filepath.Join(outer, "repo")))
	writeIn(t, outer, "loose/l.go", "package loose\n\nfunc L() {}\n")
	dir = outer
	changes, err = compare(".", "main")
	require.NoError(t, err)
	require.Equal(t, map[string]string{"changed.go": analyzer.MODIFIED, "kept.go": analyzer.ADDED, "new.go": analyzer.ADDED}, changes)
}
