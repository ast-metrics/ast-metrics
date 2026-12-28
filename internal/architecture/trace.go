package architecture

import (
	"fmt"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Trace follows first parents, so a merged change is attributed to the
// integration commit. Replaying in order keeps the last matching transition.
func (c *Change) Trace(path string) error {
	if c.TargetSHA == "" {
		return fmt.Errorf("--trace needs two revisions. Try ast-metrics arch --since HEAD~3 --to HEAD --trace")
	}
	if c.TargetSHA == c.Sha {
		return nil
	}
	r, err := repo.Open(path)
	if err != nil {
		return err
	}
	out, err := r.Git_("rev-list", "--first-parent", "--reverse", c.Sha+".."+c.TargetSHA, "--")
	if err != nil {
		return err
	}
	commits := strings.Fields(out)
	invalid := fmt.Errorf("cannot trace this range. Choose a --since commit on the first-parent history of --to, or omit --trace")
	if len(commits) == 0 {
		return invalid
	}
	// A branch that merged its base back in has no first-parent path from
	// the merge base: replay from where the branch forked. A fact that came
	// with the merged base is not in the comparison, so it is never claimed.
	if _, err := r.Git_("merge-base", "--is-ancestor", c.Sha, c.TargetSHA); err != nil {
		return invalid
	}
	parent, err := r.Resolve(commits[0] + "^1")
	if err != nil {
		return invalid
	}
	type key struct{ dir, from, to, kind string }
	identity := func(f arch.Fact) key {
		kind := f.Kind
		// The link can appear before the rest of the cycle is in place.
		switch kind {
		case arch.Cycle:
			kind = arch.Dependency
		case arch.Untangled:
			kind = arch.Dropped
		}
		return key{f.Dir, f.From, f.To, kind}
	}
	wanted := map[key]int{}
	for i, f := range c.Facts {
		wanted[identity(f)] = i
	}
	if len(wanted) == 0 {
		return nil
	}
	if len(commits) == 1 {
		for i := range c.Facts {
			c.Facts[i].Commit = commits[0]
		}
		return nil
	}
	var previous *arch.Model
	for _, sha := range append([]string{parent}, commits...) {
		graph, err := r.At(sha, "trace")
		if err != nil {
			return err
		}
		current := arch.Build(graph, arch.Options{})
		if previous != nil {
			for _, f := range arch.Diff(previous, current) {
				if f.Local {
					continue
				}
				if i, ok := wanted[identity(c.localFact(spelled(f)))]; ok {
					c.Facts[i].Commit = sha
				}
			}
		}
		previous = current
	}
	return nil
}
