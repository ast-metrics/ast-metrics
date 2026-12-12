package repo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func put(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A revision is read in a tree of its own: the checkout, its index and the
// list of worktrees stay what they were, uncommitted work included.
func TestAtReadsARevisionWithoutTouchingTheCheckout(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	put(t, dir, "go.mod", "module example.com/shop\n\ngo 1.22\n")
	put(t, dir, "app/a.go", "package app\n\nimport \"example.com/shop/store\"\n\nvar A = store.S\n")
	put(t, dir, "store/s.go", "package store\n\nvar S = 1\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "first")
	put(t, dir, "store/s.go", "package store\n\nimport \"example.com/shop/app\"\n\nvar S = app.A\n")
	git(t, dir, "commit", "-qam", "second")
	put(t, dir, "app/a.go", "package app\n\nvar A = 2 // not committed\n")

	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := r.Resolve("HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	old, err := r.At(first, "base")
	if err != nil {
		t.Fatal(err)
	}
	if got := old.Imports["store/s.go"]; len(got) != 0 {
		t.Fatalf("store imported nothing at the first commit, got %v", got)
	}
	if got := old.Imports["app/a.go"]; len(got) != 1 || got[0] != "store/s.go" {
		t.Fatalf("app imported store at the first commit, got %v", got)
	}
	now, err := r.Tree()
	if err != nil {
		t.Fatal(err)
	}
	if got := now.Imports["app/a.go"]; len(got) != 0 {
		t.Fatalf("the working tree no longer imports store from app, got %v", got)
	}
	if got := now.Imports["store/s.go"]; len(got) != 1 {
		t.Fatalf("the working tree imports app from store, got %v", got)
	}
	if status := strings.TrimSpace(git(t, dir, "status", "--short")); status != "M app/a.go" {
		t.Fatalf("the checkout changed: %q", status)
	}
	if list := strings.TrimSpace(git(t, dir, "worktree", "list")); strings.Count(list, "\n") != 0 {
		t.Fatalf("a worktree was registered:\n%s", list)
	}
}

// Two builds of the engine may read the same commit differently. A graph kept
// by another one would show the difference as a change of the project.
func TestAGraphIsKeptForTheBuildThatReadIt(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	put(t, dir, "go.mod", "module example.com/shop\n\ngo 1.22\n")
	put(t, dir, "app/a.go", "package app\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "first")
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	sha, err := r.Resolve("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	kept := func(build string) string {
		return filepath.Join(r.common, "graphs", build, graphVersion+"-"+sha+".json")
	}
	for _, stale := range []string{filepath.Join(r.common, "graphs", graphVersion+"-"+sha+".json"), kept("another")} {
		if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(stale, []byte(`{"Files":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	graph, err := r.At(sha, "base")
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Files) != 1 {
		t.Fatalf("the graph of another build was read: %d files, want 1", len(graph.Files))
	}
	if _, err := os.Stat(kept(codegraph.BuildID())); err != nil {
		t.Fatalf("the graph was not kept: %v", err)
	}

	if err := r.Purge(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.common); !os.IsNotExist(err) {
		t.Fatalf("clean left %s behind", r.common)
	}
}
