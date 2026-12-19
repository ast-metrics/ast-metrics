package scm

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// "ast-metrics review | head" closes the pipe while the command still writes.
func TestAClosedPipeLeavesNoWorktree(t *testing.T) {
	if dir := os.Getenv("AST_METRICS_TEST_CLOSED_PIPE"); dir != "" {
		defer RemoveWorktreesOnInterrupt()()
		repository := GitRepository{Path: dir}
		if _, err := repository.AddWorktree("HEAD"); err != nil {
			os.Exit(3)
		}
		for range 200 {
			fmt.Println("finding")
			time.Sleep(10 * time.Millisecond)
		}
		os.Exit(4)
	}
	if runtime.GOOS == "windows" {
		t.Skip("no SIGPIPE on Windows")
	}
	dir := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.org"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return string(out)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "one")

	cmd := exec.Command(os.Args[0], "-test.run=^TestAClosedPipeLeavesNoWorktree$")
	cmd.Env = append(os.Environ(), "AST_METRICS_TEST_CLOSED_PIPE="+dir)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	out.Close()
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 130 {
		t.Fatalf("exit: %v", err)
	}
	if list := strings.TrimSpace(git("worktree", "list")); strings.Contains(list, "\n") {
		t.Fatalf("a worktree is left behind:\n%s", list)
	}
}
