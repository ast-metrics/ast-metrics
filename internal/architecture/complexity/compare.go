package complexity

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

type Row struct {
	File, Name    string
	Before, After *Score
}

type Report struct {
	Rows                []Row
	Skipped             []string
	Ambiguous, Measured int
	Message             string
}

// Harder counts the functions that existed and gained cognitive or cyclomatic
// complexity.
func (r *Report) Harder() int {
	n := 0
	for _, row := range r.Rows {
		if row.Before != nil && row.After != nil && (row.After.Cognitive > row.Before.Cognitive || row.After.Cyclomatic > row.Before.Cyclomatic) {
			n++
		}
	}
	return n
}

func Compare(r *repo.Repo, sha, target string, base, head *codegraph.Graph) *Report {
	result := &Report{}
	revisions := sha
	if target != "" {
		revisions += ".." + target
	}
	changed, err := r.Git_("diff", "--name-only", "--no-renames", "--no-ext-diff", "-z", revisions, "--")
	if err != nil {
		return &Report{Message: "Cannot read the changed paths."}
	}
	touched := map[string]bool{}
	for p := range strings.SplitSeq(changed, "\x00") {
		touched[p] = true
	}
	old, current := map[string]bool{}, map[string]bool{}
	for _, f := range base.Files {
		old[f.Path] = true
	}
	for _, f := range head.Files {
		current[f.Path] = true
	}
	var before, after []string
	for _, f := range base.Files {
		if touched[f.Path] && !arch.IsGenerated(f.Path) {
			before = append(before, f.Path)
		}
	}
	for _, f := range head.Files {
		if (!old[f.Path] || touched[f.Path]) && !arch.IsGenerated(f.Path) {
			after = append(after, f.Path)
		}
	}
	previous := map[string]functions{}
	err = r.ReadBlobs(sha, before, func(p string, data []byte) {
		scores := measure(p, data)
		if !current[p] {
			result.compare(p, scores, functions{})
			return
		}
		previous[p] = scores
	})
	if err != nil {
		return &Report{Message: "Cannot read the base revision. No scores were compared."}
	}
	visit := func(p string, data []byte, err error) {
		left := previous[p]
		if !old[p] {
			left = functions{}
		}
		var right functions
		if err == nil {
			right = measure(p, data)
		}
		result.compare(p, left, right)
	}
	if target == "" {
		err = r.ReadWorkingFiles(after, visit)
	} else {
		err = r.ReadBlobs(target, after, func(p string, data []byte) { visit(p, data, nil) })
	}
	if err != nil {
		return &Report{Message: "Cannot read the target files. No scores were compared."}
	}
	slices.SortFunc(result.Rows, func(a, b Row) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Name, b.Name))
	})
	return result
}

func (r *Report) compare(p string, before, after functions) {
	if before == nil || after == nil {
		r.Skipped = append(r.Skipped, p)
		return
	}
	r.Measured++
	for key, a := range before {
		b, exists := after[key]
		if a == nil || exists && b == nil {
			r.Ambiguous++
			continue
		}
		if !exists || a.Cognitive != b.Cognitive || a.Cyclomatic != b.Cyclomatic {
			r.Rows = append(r.Rows, Row{p, key, a, b})
		}
	}
	for key, b := range after {
		if _, ok := before[key]; ok {
			continue
		}
		if b == nil {
			r.Ambiguous++
			continue
		}
		r.Rows = append(r.Rows, Row{p, key, nil, b})
	}
}
