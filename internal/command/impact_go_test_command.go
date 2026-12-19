package command

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
)

// Only show a pasteable command for a single module in the current
// directory. Never put shell metacharacters from repository paths into it.
var goPackagePath = regexp.MustCompile(`^[a-zA-Z0-9_./-]+$`)

func goTestCommand(root string, tests []architecture.ImpactPath) string {
	if len(tests) == 0 || root == "" {
		return ""
	}
	cwd, err := os.Getwd()
	if err != nil || cwd != root || !hasGoModule(root) {
		return ""
	}
	seen := map[string]bool{}
	args := []string{"go", "test"}
	for _, test := range tests {
		dir := path.Dir(test.File)
		if !strings.HasSuffix(test.File, "_test.go") {
			return ""
		}
		if seen[dir] {
			continue
		}
		if !localGoPackage(root, dir) {
			return ""
		}
		seen[dir] = true
		if dir != "." {
			dir = "./" + dir
		}
		args = append(args, dir)
	}
	// A longer list is not read: the whole module holds it.
	if len(seen) > 6 {
		return "go test ./..."
	}
	return strings.Join(args, " ")
}

func hasGoModule(root string) bool {
	info, err := os.Stat(filepath.Join(root, "go.mod"))
	return err == nil && info.Mode().IsRegular()
}

func localGoPackage(root, dir string) bool {
	if !goPackagePath.MatchString(dir) || !filepath.IsLocal(dir) || strings.Contains(dir, "...") {
		return false
	}
	for ; dir != "."; dir = path.Dir(dir) {
		if hasGoModule(filepath.Join(root, dir)) {
			return false
		}
	}
	return true
}
