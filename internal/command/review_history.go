package command

import (
	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/review"
	"github.com/ast-metrics/ast-metrics/internal/scm"
	pb "github.com/ast-metrics/ast-metrics/pb"
	log "github.com/sirupsen/logrus"
)

// communityFootprint projects the change onto the communities of the code as
// it stands, computed the way the report computes them, the history of the
// year included. The commits of the change itself are left out of that
// history: a branch would otherwise agree with itself.
func communityFootprint(repository *scm.GitRepository, headFiles, baseFiles []*pb.File, worktree, since string, written review.Lines) *analyzer.CommunityFootprint {
	if len(written) == 0 || len(headFiles) == 0 {
		return nil
	}
	summaries := analyzer.NewGitAnalyzer().Start(headFiles)
	if own, err := repository.CommitsBetween(since, "HEAD"); err == nil {
		forgetCommits(headFiles, own)
	} else {
		log.Debugf("the commits of the change are counted in the history: %v", err)
	}
	renamed, err := repository.Renames(since)
	if err != nil {
		log.Debugf("the files the change moved are unknown: %v", err)
	}
	return analyzer.FootprintOfChange(analyzer.CommunitiesOf(headFiles, summaries), analyzer.CodeChange{
		Base: baseFiles, HeadRoot: repository.Path, BaseRoot: worktree, Written: written, Renamed: renamed,
	})
}

// forgetCommits takes commits, named by their full hash, out of the history
// the files carry, which names them by an abbreviated one.
func forgetCommits(files []*pb.File, hashes []string) {
	if len(hashes) == 0 {
		return
	}
	prefixes := map[int]map[string]bool{}
	forgotten := func(short string) bool {
		if prefixes[len(short)] == nil {
			prefixes[len(short)] = map[string]bool{}
			for _, hash := range hashes {
				if len(hash) >= len(short) {
					prefixes[len(short)][hash[:len(short)]] = true
				}
			}
		}
		return prefixes[len(short)][short]
	}
	for _, file := range files {
		if file == nil || file.Commits == nil {
			continue
		}
		kept := file.Commits.Commits[:0]
		for _, commit := range file.Commits.Commits {
			if commit == nil || !forgotten(commit.Hash) {
				kept = append(kept, commit)
			}
		}
		file.Commits.Count -= int32(len(file.Commits.Commits) - len(kept))
		file.Commits.Commits = kept
	}
}
