package command

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/review"
	"github.com/ast-metrics/ast-metrics/internal/scm"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// checkout is a revision of a repository, read in a temporary directory.
type checkout struct{ root, worktree string }

// under gives the path of a file or directory from a parent, when it is in it.
func under(parent, path string) (string, bool) {
	rel, err := filepath.Rel(parent, path)
	return rel, err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// filesToCompareWith analyzes the sources as they are in the revision to
// compare with. The files carry the paths they have in the project, which is
// never touched: the revision is read in a worktree of its own.
func (v *AnalyzeCommand) filesToCompareWith(current []*pb.File) ([]*pb.File, error) {
	defer scm.RemoveWorktreesOnInterrupt()()
	var checkouts []checkout
	for _, summary := range v.gitSummaries {
		repository := summary.GitRepository
		sha, err := repository.ResolveRef(v.Configuration.CompareWith)
		if err != nil {
			return nil, fmt.Errorf("cannot find %q in %s. Make sure it exists locally (e.g. run: git fetch origin)", v.Configuration.CompareWith, repository.Path)
		}
		worktree, err := repository.AddWorktree(sha)
		if err != nil {
			return nil, err
		}
		defer repository.RemoveWorktree(worktree)
		checkouts = append(checkouts, checkout{summary.ReportRootDir, worktree})
	}

	// Empty, not nil: having nothing to compare with is still a comparison.
	files := []*pb.File{}
	config, err := configurationToCompareWith(v.Configuration, checkouts)
	if err != nil {
		return nil, err
	}
	if config != nil {
		parsed, err := v.ExecuteRunnerAnalysis(config)
		if err != nil {
			return nil, err
		}
		review.FillChecksums(parsed)
		files = analyzer.AnalyzeFiles(parsed, nil)
		for _, file := range files {
			for _, c := range checkouts {
				if rel, inside := under(c.worktree, file.Path); inside {
					file.Path = filepath.Join(c.root, rel)
					break
				}
			}
		}
	}
	// A file git does not hold has no other version than its own.
	for _, file := range current {
		if _, err := scm.FindGitRoot(file.Path); err != nil {
			files = append(files, file)
		}
	}
	return files, nil
}

// configurationToCompareWith points the sources at the checkouts. It is nil
// when the revision has none of them.
func configurationToCompareWith(current *configuration.Configuration, checkouts []checkout) (*configuration.Configuration, error) {
	var sources []string
	for _, source := range current.SourcesToAnalyzePath {
		for _, c := range checkouts {
			if rel, inside := under(c.root, source); inside {
				sources = append(sources, filepath.Join(c.worktree, rel))
			} else if _, inside := under(source, c.root); inside {
				sources = append(sources, c.worktree)
			}
		}
	}
	return configurationFor(current, sources)
}
