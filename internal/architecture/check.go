package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/complexity"
	"github.com/ast-metrics/ast-metrics/internal/architecture/render"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Change is what the code as it stands, uncommitted work included, does to
// the architecture since a revision. It is what whoever wrote the change,
// person or coding agent, reads before calling it done.
type Change struct {
	Scores *complexity.Report `json:"-"`
	Watch  *historyReview     `json:"-"`
	// Findings are those of the review, when it is what asked for the page.
	Findings *Findings `json:"-"`
	// Since is the revision the code is compared with, and Sha its commit.
	Since     string `json:"since"`
	To        string `json:"to,omitempty"`
	TargetSHA string `json:"targetSha,omitempty"`
	Sha       string `json:"sha"`
	// Moved tells that Since went on after the branch left it: the comparison
	// starts at the fork, which Sha names.
	Moved bool `json:"-"`
	// Before and After count the dependencies that run against the layers.
	Before int `json:"againstBefore"`
	After  int `json:"againstAfter"`
	// Cycles counts the dependencies the change adds that close a cycle
	// between components.
	Cycles int `json:"newCycles"`
	// Verdict says it in a sentence.
	Verdict string      `json:"verdict"`
	Facts   []arch.Fact `json:"facts"`
	// Copies are the lines the change wrote that exist elsewhere, and
	// Copied how many they are.
	Copies []arch.Paste `json:"copies,omitempty"`
	Copied int          `json:"copiedLines,omitempty"`
	// Scope is the directory of the repository the comparison was asked
	// about, empty for its root. Every name is spelled from there.
	Scope string `json:"scope,omitempty"`
}

// Check compares the working tree of the project a path belongs to with a
// revision: HEAD when none is named, which tells what the uncommitted work
// does.
func Check(path, since string) (*Change, error) {
	return CheckBetween(path, since, "", false)
}

// CheckForReport adds advisory file history without slowing down CI checks.
func CheckForReport(path, since string) (*Change, error) {
	return CheckBetween(path, since, "", true)
}

// CheckBetween compares two exact revisions. An empty target selects the local
// files, compared with the point where they left since.
func CheckBetween(path, since, to string, withHistory bool) (*Change, error) {
	r, err := repo.Open(path)
	if err != nil {
		return nil, err
	}
	if !r.Git {
		return nil, fmt.Errorf("%s is not a git repository: there is no revision to compare with", r.Root)
	}
	if since == "" {
		since = "HEAD"
	}
	change := &Change{Since: since, To: to, Scope: scopeOf(r, path)}
	if err := change.resolve(r); err != nil {
		return nil, err
	}
	before, after, err := change.graphs(r)
	if err != nil {
		return nil, err
	}
	base, head := arch.Build(before, arch.Options{}), arch.Build(after, arch.Options{})
	change.compare(base, head)
	if err := change.findCopies(r, head); err != nil {
		return nil, err
	}
	if withHistory {
		change.Scores = complexity.Compare(r, change.Sha, change.TargetSHA, before, after)
		change.Watch = reviewHistory(r, change.Sha, change.TargetSHA, before, after)
	}
	change.localDetails()
	return change, nil
}

// resolve finds the commits to compare.
func (c *Change) resolve(r *repo.Repo) (err error) {
	if c.Sha, err = r.Resolve(c.Since); err != nil {
		return err
	}
	if c.To != "" {
		c.TargetSHA, err = r.Resolve(c.To)
		return err
	}
	// What landed on the base after the branch left it is not this change's
	// doing. Two named revisions are compared as they are, and so are two
	// histories with nothing in common.
	if fork, err := r.MergeBase(c.Sha, "HEAD"); err == nil {
		c.Moved, c.Sha = fork != c.Sha, fork
	}
	return nil
}

func (c *Change) graphs(r *repo.Repo) (before, after *codegraph.Graph, err error) {
	if before, err = r.At(c.Sha, "check"); err != nil {
		return nil, nil, err
	}
	if c.TargetSHA == "" {
		after, err = r.Tree()
	} else {
		after, err = r.At(c.TargetSHA, "target")
	}
	return before, after, err
}

func (c *Change) compare(base, head *arch.Model) {
	c.Before, c.After = against(base), against(head)
	for _, fact := range arch.Diff(base, head) {
		// What happens between the files of one directory is the inside of
		// a component, not the shape of the project.
		if fact.Local || wiring(fact) || !c.concerns(fact) {
			continue
		}
		if fact.Kind == arch.Cycle {
			c.Cycles++
		}
		c.Facts = append(c.Facts, c.localFact(spelled(fact)))
	}
	switch {
	case c.Cycles > 0:
		c.Verdict = fmt.Sprintf("%s. Move the code rather than keep the import.", count(c.Cycles, "new dependency closes a cycle", "new dependencies close a cycle"))
	case c.After > c.Before:
		c.Verdict = fmt.Sprintf("The dependencies against the layers went from %d to %d.", c.Before, c.After)
	case len(c.Facts) == 0:
		c.Verdict = "Nothing changed in the architecture."
	case c.After < c.Before:
		c.Verdict = fmt.Sprintf("The dependencies against the layers went from %d down to %d.", c.Before, c.After)
	default:
		c.Verdict = "The architecture changed, and no cycle was added."
	}
}

// against counts the dependencies that run against the layers.
func against(m *arch.Model) int {
	if len(m.Files) == 0 {
		return 0
	}
	view := m.Map("", budget)
	return len(render.Against(view, view.Layers()))
}

// findCopies looks for the lines the change wrote that exist elsewhere.
func (c *Change) findCopies(r *repo.Repo, head *arch.Model) error {
	written := added(r, c.Sha, c.TargetSHA)
	if len(written) == 0 {
		return nil
	}
	if c.TargetSHA != "" {
		if err := readCommittedCopies(r, head, c.TargetSHA); err != nil {
			return err
		}
	} else {
		head.ReadCopies(func(path string) []byte {
			content, err := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(path)))
			if err != nil {
				return nil
			}
			return content
		})
	}
	c.Copies = head.Pasted(written.holds)
	for _, paste := range c.Copies {
		c.Copied += paste.Lines
	}
	if c.Copied > 0 {
		c.Verdict += fmt.Sprintf(" %s of this change already exist elsewhere: use what is there rather than a copy.", count(c.Copied, "line", "lines"))
	}
	return nil
}

// lines are the spans a change wrote, per file. A file with no span is new:
// all of it was written.
type lines map[string][][2]int

func (l lines) holds(path string, line int) bool {
	spans, written := l[path]
	return written && (spans == nil || slices.ContainsFunc(spans, func(s [2]int) bool { return s[0] <= line && line <= s[1] }))
}

// spelled names the parts of a fact the way the map does: what holds the own
// files of a directory is an identifier of the model, not something to read.
func spelled(f arch.Fact) arch.Fact {
	label := func(id string) string { return arch.Label("", id) }
	all := func(ids []string) []string {
		var out []string
		for _, id := range ids {
			out = append(out, label(id))
		}
		return out
	}
	for i, step := range f.ReturnSteps {
		f.ReturnSteps[i].From, f.ReturnSteps[i].To = label(step.From), label(step.To)
	}
	f.From, f.To = label(f.From), label(f.To)
	f.Path, f.Spread, f.Uses, f.UsedBy = all(f.Path), all(f.Spread), all(f.Uses), all(f.UsedBy)
	return f
}

// added reads the lines the working tree holds that a revision did not:
// per file, the spans of lines written since, first and last included. A
// file that did not exist is there with no span: all of it is new.
func added(r *repo.Repo, sha, target string) lines {
	written := lines{}
	if target != "" {
		sha += ".." + target
	} else if out, err := r.Git_("ls-files", "-z", "--others", "--exclude-standard"); err == nil {
		for _, name := range strings.Split(out, "\x00") {
			if name != "" {
				written[name] = nil
			}
		}
	}
	// The prefixes are said, whatever the configuration of git gives them.
	out, err := r.Git_("-c", "core.quotepath=off", "diff", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/", "-U0", sha, "--")
	if err != nil {
		return written
	}
	// The name of a file is said before its first hunk: inside one, a line
	// that starts with +++ is code that was added.
	file, hunks := "", false
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file, hunks = "", false
		case !hunks && strings.HasPrefix(line, "+++ "):
			file = diffPath(line[4:], "b/")
		case strings.HasPrefix(line, "@@ ") && file != "":
			hunks = true
			// @@ -a,b +c,d @@
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			var from, n int
			if _, err := fmt.Sscanf(fields[2], "+%d,%d", &from, &n); err != nil {
				if _, err := fmt.Sscanf(fields[2], "+%d", &from); err != nil {
					continue
				}
				n = 1
			}
			if n > 0 {
				written[file] = append(written[file], [2]int{from, from + n - 1})
			}
		}
	}
	return written
}

// diffPath reads the path a header line of a diff names after its prefix:
// empty for /dev/null. git ends a name that holds a space with a tab, and
// writes one that holds a quote or a control character between quotes.
func diffPath(named, prefix string) string {
	named = strings.TrimSuffix(named, "\t")
	if len(named) > 1 && named[0] == '"' {
		if plain, err := strconv.Unquote(named); err == nil {
			named = plain
		}
	}
	if named == "/dev/null" || !strings.HasPrefix(named, prefix) {
		return ""
	}
	return named[len(prefix):]
}

// Broke tells whether the change made the architecture worse: a new cycle,
// or more dependencies against the layers.
func (c *Change) Broke() bool { return c.Cycles > 0 || c.After > c.Before }

// Text writes the change for a terminal or for an agent to read.
func (c *Change) Text() string {
	var b strings.Builder
	if c.To != "" {
		fmt.Fprintf(&b, "Architecture from %s to %s (%s)\n  %s\n", c.Since, c.To, c.TargetSHA[:min(8, len(c.TargetSHA))], c.Verdict)
	} else {
		from := c.Since
		if c.Moved {
			from += " (from " + c.Sha[:min(8, len(c.Sha))] + ", where the branch left it)"
		}
		fmt.Fprintf(&b, "Architecture since %s\n  %s\n", from, c.Verdict)
	}
	if c.Before != c.After || c.After > 0 {
		fmt.Fprintf(&b, "  Dependencies against the layers: %d before, %d now.\n", c.Before, c.After)
	}
	for _, f := range c.Facts {
		where := ""
		if f.Dir != "" {
			where = " (in " + f.Dir + ")"
		}
		switch f.Kind {
		case arch.Cycle:
			fmt.Fprintf(&b, "\n  ✗ %s now imports %s, which already depends on it: a cycle%s\n", f.From, f.To, where)
			if len(f.Path) > 1 {
				fmt.Fprintf(&b, "      the way back: %s\n", strings.Join(f.Path, " → "))
			}
		case arch.Dependency:
			fmt.Fprintf(&b, "\n  + %s depends on %s for the first time%s\n", f.From, f.To, where)
			if len(f.Spread) > 0 {
				fmt.Fprintf(&b, "      so %s now %s on it too\n", listed(f.Spread, 4), map[bool]string{true: "depends", false: "depend"}[len(f.Spread) == 1])
			}
		case arch.Component:
			fmt.Fprintf(&b, "\n  + new component %s%s: %s\n", f.From, where, count(f.Files, "file", "files"))
		case arch.Untangled:
			fmt.Fprintf(&b, "\n  ✓ %s no longer imports %s: a cycle is gone%s\n", f.From, f.To, where)
		case arch.Dropped:
			fmt.Fprintf(&b, "\n  − %s no longer depends on %s%s\n", f.From, f.To, where)
		case arch.Disappeared:
			fmt.Fprintf(&b, "\n  − %s is gone%s\n", f.From, where)
		}
		if f.Commit != "" {
			fmt.Fprintf(&b, "      Component or link changed in %.12s\n", f.Commit)
		}
		for _, s := range f.Samples {
			fmt.Fprintf(&b, "      %s imports %s\n", s[0], s[1])
		}
		if f.Imports > len(f.Samples) && len(f.Samples) > 0 {
			fmt.Fprintf(&b, "      and %d more\n", f.Imports-len(f.Samples))
		}
	}
	for i, paste := range c.Copies {
		if i == 8 {
			fmt.Fprintf(&b, "\n  and %d more copies\n", len(c.Copies)-i)
			break
		}
		fmt.Fprintf(&b, "\n  ≈ %s:%d holds %d lines that already exist in %s:%d\n", paste.File, paste.Line, paste.Lines, paste.In, paste.At)
	}
	return b.String()
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func listed(items []string, max int) string {
	if len(items) > max {
		items = append(append([]string(nil), items[:max]...), fmt.Sprintf("%d more", len(items)-max))
	}
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// ReadCopies visits files in model order. Fetch bounded batches so we never
// need a second checkout or a full repository of source buffers in memory.
func readCommittedCopies(r *repo.Repo, m *arch.Model, target string) error {
	var readErr error
	next := 0
	batch := map[string][]byte{}
	m.ReadCopies(func(name string) []byte {
		if readErr != nil {
			return nil
		}
		if len(batch) == 0 {
			var paths []string
			for end := min(next+128, len(m.Files)); next < end; next++ {
				paths = append(paths, m.Files[next].Path)
			}
			readErr = r.ReadBlobs(target, paths, func(path string, data []byte) { batch[path] = data })
		}
		data := batch[name]
		delete(batch, name)
		return data
	})
	return readErr
}
