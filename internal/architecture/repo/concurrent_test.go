package repo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

func TestRevisionsReadTogetherDoNotMix(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	git("init", "-q")
	const revisions, files = 4, 60
	var shas []string
	r, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for rev := range revisions {
		// Each revision chains the files in a different order.
		for i := range files {
			src := fmt.Sprintf("import {f} from './f%d'; export const g = %d\n", (i+rev+1)%files, rev)
			if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("f%d.ts", i)), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git("add", ".")
		git("commit", "-qm", "next")
		sha, err := r.Resolve("HEAD")
		if err != nil {
			t.Fatal(err)
		}
		shas = append(shas, sha)
	}
	want := make([]*codegraph.Graph, revisions)
	for i, sha := range shas {
		if want[i], err = r.At(sha, "alone"); err != nil {
			t.Fatal(err)
		}
	}
	for range 5 {
		if err := os.RemoveAll(r.common); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for i, sha := range shas {
			wg.Go(func() {
				got, err := r.At(sha, "shared")
				if err != nil || !reflect.DeepEqual(got.Imports, want[i].Imports) {
					t.Errorf("revision %d read differently among others: %v", i, err)
				}
			})
		}
		wg.Wait()
	}
	left, _ := filepath.Glob(filepath.Join(r.common, "src-shared-*"))
	locks, _ := filepath.Glob(filepath.Join(r.common, "*.lock"))
	if len(left)+len(locks) != 0 {
		t.Fatal("left behind", left, locks)
	}
}

func TestOpenSaysWhenGitRefusesTheRepository(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	// CI runners trust every directory (safe.directory = *), which would
	// silence the ownership check: read no machine configuration.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
	if _, err := Open(root); err == nil {
		t.Fatal("a repository git refuses to read is not a missing repository")
	}
}
