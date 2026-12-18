package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/storage"
)

func TestCommandCleanupWorkspace(t *testing.T) {
	// clean also purges the repository cache shared by all worktrees.
	// Never run it against the developer's checkout, even with TMPDIR set.
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("GIT_WORK_TREE", root)
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))
	t.Setenv("GIT_COMMON_DIR", filepath.Join(root, ".git"))
	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	cache := filepath.Join(".git", "ast-metrics-architecture")
	if err := os.MkdirAll(cache, 0755); err != nil {
		t.Fatal(err)
	}
	work := storage.Default()
	work.Ensure()
	if _, err := os.Stat(work.Path()); err != nil {
		t.Fatal(err)
	}
	if err := NewCleanCommand(work).Execute(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{work.Path(), cache} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("expected removal of %s, got %v", dir, err)
		}
	}
}
