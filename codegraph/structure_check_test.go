package codegraph

import (
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
)

// TestStructureOnlyReadsTheSameGraph compares, on real repositories named
// in CHECK_REPOS, the graph read from whole files with their metrics and the one read from
// the structure alone, slimmed.
func TestStructureOnlyReadsTheSameGraph(t *testing.T) {
	for _, root := range strings.Fields(os.Getenv("CHECK_REPOS")) {
		out, err := exec.Command("git", "-C", root, "ls-files").Output()
		if err != nil {
			t.Fatal(err)
		}
		files := strings.Fields(string(out))
		read := func(metrics bool) *Graph {
			withMetrics, keepAll = metrics, metrics || os.Getenv("KEEP_ALL") != ""
			memoLock.Lock()
			memo = map[string]map[string]*pb.File{}
			memoLock.Unlock()
			g, err := Parse(root, files, Options{})
			if err != nil {
				t.Fatal(err)
			}
			return g
		}
		full, light := read(true), read(false)
		withMetrics, keepAll = false, false
		same := reflect.DeepEqual(full.Files, light.Files) && reflect.DeepEqual(full.Imports, light.Imports) && reflect.DeepEqual(full.Libraries, light.Libraries)
		t.Logf("%s: %d files, %d importing, same=%v", root, len(full.Files), len(full.Imports), same)
		if !same {
			for i := range full.Files {
				if i < len(light.Files) && full.Files[i] != light.Files[i] {
					t.Errorf("file differs: %+v / %+v", full.Files[i], light.Files[i])
					break
				}
			}
			for from, to := range full.Imports {
				if !reflect.DeepEqual(to, light.Imports[from]) {
					t.Errorf("imports of %s differ: %v / %v", from, to, light.Imports[from])
					break
				}
			}
		}
	}
}
