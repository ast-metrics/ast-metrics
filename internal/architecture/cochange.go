package architecture

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

const sampleSize = 300
const fileLimit = 30

type historyReview struct {
	Groups                    []historyGroup
	Scanned, Skipped, Matches int
	Message                   string
}

type historyGroup struct {
	Source     string
	Candidates []candidate
}

type candidate struct {
	File                              string
	Together, Total, Percent, Reverse int
	Evidence                          []observation
}

type observation struct {
	Commit   string
	Together bool
}

// Use the resolved base commit, not HEAD. The PR must not train its own hints.
// Restrict suggestions to analyzed files present on both sides. A deleted or
// renamed path is not a request to recreate the old file.
func reviewHistory(r *repo.Repo, sha, target string, base, head *codegraph.Graph) *historyReview {
	unavailable := &historyReview{Message: "Could not read the Git history. Check the local checkout and try again."}
	revisions := sha
	if target != "" {
		revisions += ".." + target
	}
	diff, err := r.Git_("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", revisions, "--")
	if err != nil {
		return unavailable
	}
	touched := map[string]bool{}
	for name := range strings.SplitSeq(diff, "\x00") {
		touched[name] = true
	}
	eligible := map[string]bool{}
	for _, f := range base.Files {
		eligible[f.Path] = true
	}
	tracked := map[string]bool{}
	changed := false
	for _, f := range head.Files {
		if eligible[f.Path] && !arch.IsGenerated(f.Path) {
			tracked[f.Path] = touched[f.Path]
			changed = changed || touched[f.Path]
		}
	}
	if !changed {
		return &historyReview{Message: "No edits to existing source or test files. New files have no previous changes to compare."}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "log", fmt.Sprintf("-n%d", sampleSize), "--no-merges", "--min-parents=1", "--format=%x00%H", "--no-show-signature", "--no-renames", "--no-ext-diff", "--no-textconv", "-w", "--numstat", "-z", sha, "--")
	cmd.Dir = r.Root
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return unavailable
	}
	sample, err := readSample(pipe, tracked)
	if err != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		return &historyReview{Message: "History took longer than five seconds. The architecture comparison is still available."}
	}
	if err != nil || waitErr != nil {
		return unavailable
	}
	return sample
}

type edits map[string][]string

// NUL-delimited numstat keeps tabs and newlines in filenames intact.
// Hold at most one small commit's paths while streaming Git output.
func readSample(r io.Reader, tracked map[string]bool) (*historyReview, error) {
	result := &historyReview{}
	commits := edits{}
	var sha string
	var files []string
	size := 0
	flush := func() {
		if sha == "" {
			return
		}
		result.Scanned++
		if size > fileLimit {
			result.Skipped++
			return
		}
		for _, file := range files {
			commits[file] = append(commits[file], sha)
		}
	}
	scanner := bufio.NewScanner(r)
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		for i, b := range data {
			if b == 0 {
				return i + 1, data[:i], nil
			}
		}
		if atEOF && len(data) > 0 {
			return 0, nil, io.ErrUnexpectedEOF
		}
		return 0, nil, nil
	})
	for scanner.Scan() {
		part := scanner.Text()
		// A whitespace-only commit can leave a bare newline before the next header.
		if part == "" || part == "\n" {
			flush()
			if !scanner.Scan() {
				return nil, io.ErrUnexpectedEOF
			}
			sha = scanner.Text()
			if _, err := hex.DecodeString(sha); err != nil || (len(sha) != 40 && len(sha) != 64) {
				return nil, fmt.Errorf("invalid commit header")
			}
			files = files[:0]
			size = 0
			continue
		}
		cols := strings.SplitN(part, "\t", 3)
		if len(cols) != 3 {
			return nil, fmt.Errorf("invalid numstat record")
		}
		size++
		if _, ok := tracked[cols[2]]; ok && size <= fileLimit {
			files = append(files, cols[2])
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	flush()
	result.rank(commits, tracked)
	return result, nil
}

func (h *historyReview) rank(commits edits, tracked map[string]bool) {
	// Index only untouched candidates by commit. This avoids comparing
	// unrelated files in every pair of the repository.
	byCommit := map[string][]string{}
	for file, ids := range commits {
		if !tracked[file] && len(ids) >= 3 {
			for _, id := range ids {
				byCommit[id] = append(byCommit[id], file)
			}
		}
	}
	for source, ids := range commits {
		if !tracked[source] || len(ids) < 3 {
			continue
		}
		hits := map[string]int{}
		for _, id := range ids {
			for _, file := range byCommit[id] {
				hits[file]++
			}
		}
		group := historyGroup{Source: source}
		for file, n := range hits {
			if n < 3 || n*2 < len(ids) {
				continue
			}
			group.Candidates = append(group.Candidates, candidate{File: file, Together: n, Total: len(ids), Percent: percentOf(n, len(ids)), Reverse: percentOf(n, len(commits[file]))})
		}
		if len(group.Candidates) == 0 {
			continue
		}
		sort.Slice(group.Candidates, func(i, j int) bool {
			a, b := group.Candidates[i], group.Candidates[j]
			if a.Together != b.Together {
				return a.Together > b.Together
			}
			return a.File < b.File
		})
		h.Matches += len(group.Candidates)
		h.Groups = append(h.Groups, group)
	}
	sort.Slice(h.Groups, func(i, j int) bool {
		a, b := h.Groups[i], h.Groups[j]
		x, y := a.Candidates[0], b.Candidates[0]
		if x.Together != y.Together {
			return x.Together > y.Together
		}
		if x.Total != y.Total {
			return x.Total < y.Total
		}
		return a.Source < b.Source
	})
	// Preserve the denominator even when the visible history is shorter.
	for i := range h.Groups {
		group := &h.Groups[i]
		for j := range group.Candidates {
			c := &group.Candidates[j]
			seen := map[string]bool{}
			for _, id := range commits[c.File] {
				seen[id] = true
			}
			ids := commits[group.Source]
			for _, id := range ids[:min(len(ids), 16)] {
				c.Evidence = append(c.Evidence, observation{id[:8], seen[id]})
			}
		}
	}
	if h.Scanned == 0 {
		h.Message = "No earlier commits are available. A shallow checkout may need more history."
	} else if h.Matches == 0 {
		h.Message = "No unchanged file met the review threshold in the available history."
	}
}

func percentOf(a, b int) int { return (100*a + b/2) / b }
