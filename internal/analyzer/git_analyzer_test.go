package analyzer

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
)

func TestNewGitAnalyzer(t *testing.T) {
	analyzer := NewGitAnalyzer()
	if analyzer == nil {
		t.Error("expected non-nil GitAnalyzer")
	}
}

func TestGitAnalyzer_Start_EmptyFiles(t *testing.T) {
	analyzer := NewGitAnalyzer()

	results := analyzer.Start([]*pb.File{})

	if results == nil {
		t.Error("expected non-nil results")
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results for empty files, got %d", len(results))
	}
}

func TestGitAnalyzer_MatchesFilesThroughASymlink(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}

	real := t.TempDir()
	linkDir := t.TempDir()
	link := filepath.Join(linkDir, "repo")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	source := filepath.Join(real, "lib.rb")
	if err := os.WriteFile(source, []byte("def f\n  1\nend\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = real
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
			"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com",
			"GIT_AUTHOR_DATE=2026-06-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-06-01T00:00:00Z",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %s", args, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", "lib.rb")
	git("commit", "-q", "-m", "add lib")

	file := &pb.File{Path: filepath.Join(link, "lib.rb")}
	NewGitAnalyzer().Start([]*pb.File{file})
	if file.Commits == nil || file.Commits.Count == 0 {
		t.Fatalf("commit through the symlink was not attached, count=%v", file.Commits)
	}
	if file.Commits.Commits[0].Author != "Ada" {
		t.Fatalf("author = %q", file.Commits.Commits[0].Author)
	}
}

func TestGitAnalyzer_Start_WithFiles(t *testing.T) {
	analyzer := NewGitAnalyzer()

	files := []*pb.File{
		{Path: "/test/file1.go"},
		{Path: "/test/file2.go"},
	}

	results := analyzer.Start(files)

	if results == nil {
		t.Error("expected non-nil results")
	}
}
