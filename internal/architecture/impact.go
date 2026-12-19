package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Impact describes potential dependents of source files. Paths follow import
// direction from the dependent back to a target, never across revisions.
type Impact struct {
	TypeScriptExports        []Export     `json:"typeScriptExports,omitempty"`
	TypeScriptExportsSkipped []string     `json:"typeScriptExportsSkipped,omitempty"`
	GoExports                []GoExport   `json:"goExports,omitempty"`
	GoExportsSkipped         []string     `json:"goExportsSkipped,omitempty"`
	Root                     string       `json:"-"` // Local directory for commands suggested by the CLI.
	MaxDepth                 int          `json:"maxDepth"`
	Base                     string       `json:"base,omitempty"`
	Targets                  []string     `json:"targets"`
	Skipped                  []string     `json:"skipped"`
	Direct                   []ImpactPath `json:"direct"`
	Indirect                 []ImpactPath `json:"indirect"`
	Tests                    []ImpactPath `json:"tests"`
}

type ImpactPath struct {
	File string   `json:"file"`
	Path []string `json:"path"`
	// Snapshot says which graph provides this evidence.
	Snapshot       string          `json:"snapshot"`
	PackageImports []PackageImport `json:"packageImports,omitempty"`
}

// PackageImport marks a step of a path where the Go resolver could
// identify the package but could not attribute the dependency to one file.
type PackageImport struct {
	From      string `json:"from"`
	Directory string `json:"directory"`
}

// FileImpact accepts explicit files or directories relative to dir. Without files it reads
// the Git diff, including staged, unstaged and untracked source files.
func FileImpact(dir string, names []string, base string, depth int, testsOnly bool) (*Impact, error) {
	if depth < 0 {
		return nil, fmt.Errorf("use --max-depth 1 for direct dependencies or 0 for all levels")
	}
	r, err := repo.Open(dir)
	if err != nil {
		return nil, err
	}
	targets, sha, err := impactTargets(r, dir, names, base)
	if err != nil {
		return nil, err
	}
	r.TestHelpers = true
	head, previous, err := impactGraphs(r, targets, sha)
	if err != nil {
		return nil, err
	}
	targets, err = filesUnder(r.Root, targets, head, len(names) > 0)
	if err != nil {
		return nil, err
	}
	result := traceImpact(head, previous, targets, depth)
	result.Base = sha
	result.Root = r.Root
	if len(names) > 0 && len(result.Skipped) > 0 {
		return nil, fmt.Errorf("cannot analyze %q. Make sure the language is supported and the file is not ignored by Git", result.Skipped[0])
	}
	if !testsOnly && len(result.Targets) > 0 {
		result.GoExports, result.GoExportsSkipped = goAPI.scan(result, r, head, previous)
		result.TypeScriptExports, result.TypeScriptExportsSkipped = typeScriptAPI.scan(result, r, head, previous)
	}
	return result, nil
}

func impactTargets(r *repo.Repo, dir string, names []string, base string) ([]string, string, error) {
	if len(names) == 0 {
		return changedPaths(r, base)
	}
	if base != "" {
		return nil, "", fmt.Errorf("choose either file paths or --base. Remove the paths to check the whole branch")
	}
	var targets []string
	for _, name := range names {
		path, err := impactPath(r, dir, name)
		if err != nil {
			return nil, "", err
		}
		targets = append(targets, path)
	}
	return targets, "", nil
}

// filesUnder replaces each directory named by the source files it holds. Its
// tests are left out of the targets, so that they are suggested like any other.
func filesUnder(root string, targets []string, head *codegraph.Graph, named bool) ([]string, error) {
	if !named {
		return targets, nil
	}
	var out []string
	for _, target := range targets {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(target)))
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%s does not exist", target)
		}
		if err != nil || !info.IsDir() {
			out = append(out, target)
			continue
		}
		before := len(out)
		for _, file := range head.Files {
			if !file.Test && (target == "." || strings.HasPrefix(file.Path, target+"/")) {
				out = append(out, file.Path)
			}
		}
		if len(out) == before {
			return nil, fmt.Errorf("no supported source file in %s", target)
		}
	}
	return out, nil
}

func impactPath(r *repo.Repo, dir, name string) (string, error) {
	if !filepath.IsAbs(name) {
		name = filepath.Join(dir, name)
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	// Git reports a physical root even when --root uses a symlink.
	if r.Git {
		if parent, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
			abs = filepath.Join(parent, filepath.Base(abs))
		}
	}
	rel, err := filepath.Rel(r.Root, abs)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("file outside project: %s", name)
	}
	return filepath.ToSlash(rel), nil
}

func changedPaths(r *repo.Repo, base string) ([]string, string, error) {
	if !r.Git {
		return nil, "", fmt.Errorf("no Git repository here. Pass a source file, for example ast-metrics impact src/store.go")
	}
	if base == "" {
		base = "HEAD"
	}
	sha, err := r.Resolve(base)
	if err != nil {
		return nil, "", err
	}
	sha, err = r.MergeBase(sha, "HEAD")
	if err != nil {
		return nil, "", err
	}
	changed, err := r.Git_("diff", "--name-only", "--no-renames", "--no-ext-diff", "-z", sha, "--")
	if err != nil {
		return nil, "", err
	}
	added, err := r.Git_("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, "", err
	}
	if changed == "" && added == "" {
		return nil, sha, nil
	}
	return strings.Split(strings.TrimSuffix(changed+added, "\x00"), "\x00"), sha, nil
}

func impactGraphs(r *repo.Repo, targets []string, sha string) (*codegraph.Graph, *codegraph.Graph, error) {
	if len(targets) == 0 {
		return &codegraph.Graph{}, nil, nil
	}
	head, err := r.Tree()
	if err != nil || sha == "" {
		return head, nil, err
	}
	previous, err := r.At(sha, "impact")
	return head, previous, err
}
