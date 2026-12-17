package scm

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestChangedLinesSaysWhereTheChangeWrote(t *testing.T) {
	repo := newTestRepository(t)
	repo.write("kept.txt", "1\n2\n3\n4\n5\n6\n")
	repo.write("moved.txt", "a\nb\nc\n")
	repo.write("gone.txt", "x\n")
	repo.git(repo.path, "add", "-A")
	repo.git(repo.path, "-c", "user.name=t", "-c", "user.email=t@example.org", "commit", "-qm", "first")

	// line 2 rewritten, lines 4 and 5 removed, a line added at the end
	repo.write("kept.txt", "1\ntwo\n3\n6\n7\n")
	repo.git(repo.path, "mv", "moved.txt", "elsewhere.txt")
	if err := os.Remove(filepath.Join(repo.path, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	repo.write("new.txt", "n\n")

	changed, err := (&GitRepository{Path: repo.path}).ChangedLines("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][][2]int{
		"kept.txt": {{2, 2}, {3, 3}, {5, 5}},
		"new.txt":  nil,
	}
	if !reflect.DeepEqual(changed, want) {
		t.Errorf("changed = %v, want %v", changed, want)
	}
	renames, err := (&GitRepository{Path: repo.path}).Renames("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"moved.txt": "elsewhere.txt"}; !reflect.DeepEqual(renames, want) {
		t.Errorf("renames = %v, want %v", renames, want)
	}
}

func TestSpanOfHunk(t *testing.T) {
	for header, want := range map[string][2]int{
		"@@ -3 +3 @@":            {3, 3},
		"@@ -3,2 +4,5 @@ func x": {4, 8},
		"@@ -4,2 +3,0 @@":        {3, 3},
		"@@ -1,2 +0,0 @@":        {1, 1},
	} {
		if got, ok := spanOfHunk(header); !ok || got != want {
			t.Errorf("%q: got %v, want %v", header, got, want)
		}
	}
}
