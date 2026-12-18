package architecture

import (
	"path"
	"sort"
	"strings"
)

// Choose a more useful explanation when a test directly depends on
// multiple changed files. A matching name never creates a dependency.
func (prior impactParent) prefer(file, target string, packages int, test bool) bool {
	if packages != prior.packages {
		return packages < prior.packages
	}
	return test && prior.depth == 1 && companionTest(file, target) && !companionTest(file, prior.next)
}

func sortImpactPaths(group []ImpactPath, tests bool) {
	sort.Slice(group, func(i, j int) bool {
		a, b := group[i], group[j]
		if len(a.Path) != len(b.Path) {
			return len(a.Path) < len(b.Path)
		}
		if tests {
			if len(a.PackageImports) != len(b.PackageImports) {
				return len(a.PackageImports) < len(b.PackageImports)
			}
			if len(a.Path) == 2 {
				x, y := companionTest(a.File, a.Path[1]), companionTest(b.File, b.Path[1])
				if x != y {
					return x
				}
			}
		}
		return a.File < b.File
	})
}

func companionTest(test, source string) bool {
	if path.Dir(test) != path.Dir(source) {
		return false
	}
	base := strings.TrimSuffix(path.Base(source), path.Ext(source))
	name := strings.TrimSuffix(path.Base(test), path.Ext(test))
	switch name {
	case base + "_test", base + "_spec", base + ".test", base + ".spec", "test_" + base, base + "Test", base + "Tests":
		return true
	}
	return false
}
