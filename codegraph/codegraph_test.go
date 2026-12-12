package codegraph

import (
	pb "github.com/ast-metrics/ast-metrics/pb"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	log "github.com/sirupsen/logrus"
)

func write(t *testing.T, root string, files map[string]string) []string {
	t.Helper()
	var tree []string
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		tree = append(tree, rel)
	}
	return tree
}

var shop = map[string]string{
	"go.mod":           "module example.com/shop\n\ngo 1.22\n",
	"cmd/main.go":      "package main\n\nimport \"example.com/shop/order\"\n\nfunc main() { order.Place() }\n",
	"order/order.go":   "package order\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/shop/store\"\n)\n\nfunc Place() { fmt.Println(store.Save()) }\n",
	"store/store.go":   "package store\n\nfunc Save() int { return 1 }\n",
	"app/models.py":    "class User:\n    pass\n",
	"app/views.py":     "from app.models import User\n\ndef show():\n    return User()\n",
	"app/__init__.py":  "",
	"README.md":        "not code\n",
	"store/notes.json": "{}",
}

func TestParseResolvesImportsAcrossLanguages(t *testing.T) {
	root := t.TempDir()
	graph, err := Parse(root, write(t, root, shop), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Files) != 6 {
		t.Fatalf("6 source files expected, got %d: %+v", len(graph.Files), graph.Files)
	}
	want := map[string][]string{
		"cmd/main.go":    {"order/order.go"},
		"order/order.go": {"store/store.go"},
		"app/views.py":   {"app/models.py"},
	}
	for from, targets := range want {
		if got := graph.Imports[from]; !reflect.DeepEqual(got, targets) {
			t.Errorf("%s imports %v, want %v", from, got, targets)
		}
	}
	if libs := graph.Libraries["order/order.go"]; !reflect.DeepEqual(libs, []string{"fmt"}) || !graph.Standard["fmt"] {
		t.Errorf("fmt should be a standard library of order.go, got %v (standard: %v)", libs, graph.Standard)
	}
}

func TestParseGivesTheSameGraphFromTheCache(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	tree := write(t, root, shop)
	// A test binary has no version: name the build so that the cache is used.
	buildOnce.Do(func() {})
	buildKey = "test"
	first, err := Parse(root, tree, Options{CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	memoLock.Lock()
	memo = map[string]map[string]*pb.File{}
	memoLock.Unlock()
	second, err := Parse(root, tree, Options{CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	if first.Parsed != 6 || second.Parsed != 0 {
		t.Fatalf("parsed %d then %d files, want 6 then 0", first.Parsed, second.Parsed)
	}
	first.Parsed, second.Parsed = 0, 0
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("the cached graph differs:\n%+v\n%+v", first, second)
	}
}

// A dependency bumped in a manifest changes nothing to what a file is
// parsed from; the module renamed changes everything under it.
func TestCacheSurvivesAManifestThatKeepsItsName(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	tree := write(t, root, shop)
	buildOnce.Do(func() {})
	buildKey = "test"
	forget := func() {
		memoLock.Lock()
		memo = map[string]map[string]*pb.File{}
		memoLock.Unlock()
	}
	if _, err := Parse(root, tree, Options{CacheDir: cache}); err != nil {
		t.Fatal(err)
	}
	forget()
	write(t, root, map[string]string{"go.mod": "module example.com/shop\n\ngo 1.23\n\nrequire example.com/other v1.2.3\n"})
	bumped, err := Parse(root, tree, Options{CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	if bumped.Parsed != 0 {
		t.Fatalf("a bumped go.mod made %d files new", bumped.Parsed)
	}
	forget()
	write(t, root, map[string]string{"go.mod": "module example.com/store\n\ngo 1.23\n"})
	renamed, err := Parse(root, tree, Options{CacheDir: cache})
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Parsed != 6 {
		t.Fatalf("a renamed module must make the 6 files under it new, got %d", renamed.Parsed)
	}
	if len(renamed.Imports["cmd/main.go"]) != 0 {
		t.Fatalf("example.com/shop/order is no longer this module, got %v", renamed.Imports["cmd/main.go"])
	}
}

// The level of the log belongs to the program: --verbose has to survive a graph.
func TestParseGivesTheLogLevelBack(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.DebugLevel)
	imports(t, map[string]string{"a.py": "import os\n"})
	if got := log.GetLevel(); got != log.DebugLevel {
		t.Errorf("the log level is %s after a graph was read, want debug", got)
	}
}
