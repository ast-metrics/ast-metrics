package command

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/stretchr/testify/require"
)

type unavailableGoRunner struct{ golang.GolangRunner }

func (*unavailableGoRunner) Ensure() error { return errors.New("runner unavailable") }

func TestReviewCleansUpCheckoutWhenHeadFails(t *testing.T) {
	root := t.TempDir()
	inRepository(t, root, "init", "-q", "-b", "main")
	writeIn(t, root, "f.go", "package p\n")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "base")
	writeIn(t, root, "f.go", "package p\nfunc Changed() {}\n")
	list := func() string {
		t.Helper()
		data, err := exec.Command("git", "-C", root, "worktree", "list", "--porcelain").Output()
		require.NoError(t, err)
		return string(data)
	}
	before := list()
	config := configuration.NewConfiguration()
	require.NoError(t, config.SetSourcesToAnalyzePath([]string{root}))
	cmd := NewReviewCommand(config, io.Discard, []engine.Engine{&unavailableGoRunner{}})
	cmd.BaseRef = "HEAD"
	require.ErrorContains(t, cmd.Execute(), "runner unavailable")
	require.Equal(t, before, list())
}

func TestReviewDoesNotCheckoutIntoSourcesDuringDiscovery(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.True(t, tempOutsideRepo(root))
	nested := filepath.Join(root, "tmp")
	require.NoError(t, os.Mkdir(nested, 0700))
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, nested)
	}
	require.False(t, tempOutsideRepo(root))
}
