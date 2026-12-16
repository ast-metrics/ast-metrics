package scm

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ChangedLines reads what the working tree, uncommitted work included,
// changed since a revision, line by line. Each file is named from the root of
// the repository, with slashes, and holds the spans of its lines (first and
// last, from 1) that were written since, or next to which lines were removed:
// a removal is the line it left the code on. A file git does not track yet is
// listed with no span: all of it is new. Renames are followed, so a file
// moved and left as it was is not listed at all.
func (git *GitRepository) ChangedLines(since string) (map[string][][2]int, error) {
	changed := map[string][][2]int{}
	untracked, err := git.output("ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Split(untracked, "\x00") {
		if name != "" {
			changed[name] = nil
		}
	}
	// The prefixes are said, whatever the configuration of git gives them.
	diff, err := git.output("-c", "core.quotepath=off", "diff", "--no-color", "--no-ext-diff", "-M",
		"--src-prefix=a/", "--dst-prefix=b/", "-U0", since, "--")
	if err != nil {
		return nil, err
	}
	// The name of a file is said before its first hunk: inside one, a line
	// that starts with +++ is code that was added.
	file, hunks := "", false
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file, hunks = "", false
		case !hunks && strings.HasPrefix(line, "+++ "):
			file = pathInDiff(line[4:], "b/")
		case strings.HasPrefix(line, "@@ ") && file != "":
			hunks = true
			if span, ok := spanOfHunk(line); ok {
				changed[file] = append(changed[file], span)
			}
		}
	}
	return changed, nil
}

// spanOfHunk reads the lines a hunk header gives the new side of a file:
// "@@ -a,b +c,d @@" covers c to c+d-1, and a hunk removing lines only
// (d = 0) stands on line c, the one the removed lines followed.
func spanOfHunk(header string) ([2]int, bool) {
	fields := strings.Fields(header)
	if len(fields) < 3 || !strings.HasPrefix(fields[2], "+") {
		return [2]int{}, false
	}
	start, count := fields[2][1:], "1"
	if comma := strings.IndexByte(start, ','); comma >= 0 {
		start, count = start[:comma], start[comma+1:]
	}
	from, err := strconv.Atoi(start)
	if err != nil {
		return [2]int{}, false
	}
	n, err := strconv.Atoi(count)
	if err != nil {
		return [2]int{}, false
	}
	if n == 0 {
		from = max(from, 1)
		return [2]int{from, from}, true
	}
	return [2]int{from, from + n - 1}, true
}

// pathInDiff reads the path a header line of a diff names after its prefix:
// empty for /dev/null. git ends a name that holds a space with a tab, and
// writes one that holds a quote or a control character between quotes.
func pathInDiff(named, prefix string) string {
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

// Renames reads the files the working tree holds under another name than at
// a revision: the name at the revision, from the root of the repository,
// gives the name now.
func (git *GitRepository) Renames(since string) (map[string]string, error) {
	out, err := git.output("diff", "--no-color", "--no-ext-diff", "-M", "--name-status", "-z", since, "--")
	if err != nil {
		return nil, err
	}
	renames := map[string]string{}
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		status := fields[i]
		switch {
		case strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C"):
			if i+2 < len(fields) && strings.HasPrefix(status, "R") {
				renames[fields[i+1]] = fields[i+2]
			}
			i += 2
		case status != "":
			i++
		}
	}
	return renames, nil
}

// CommitsBetween lists the full hashes of the commits reachable from to and
// not from from: the commits of a branch since it left its base.
func (git *GitRepository) CommitsBetween(from, to string) ([]string, error) {
	out, err := git.output("rev-list", from+".."+to)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

func (git *GitRepository) output(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = git.Path
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}
