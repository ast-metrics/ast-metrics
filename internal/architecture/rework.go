package architecture

import (
	"bufio"
	"bytes"
	"fmt"
	"hash/fnv"
	"os/exec"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// soon is how long after it was written a line has to last not to count
// as rewritten: the two weeks GitClear measures churn over.
const soon = 14 * 24 * time.Hour

// Rework reads the patches of the last year and counts, for the files of
// a model, the lines the commits wrote and those another commit
// removed or changed less than two weeks later.
//
// A line is followed by what it says, not by where it stands: the history
// of a repository is not a line, and the same file is changed on several
// branches at once. A line a commit removes and writes again, there or in
// another file, was moved or indented: it is neither written nor
// rewritten. Lines that say nothing (a brace, a comment) are not counted,
// nor those written in the last two weeks, which have not had the time.
//
// A pull request squashed on merge hides what was rewritten inside it:
// what this counts is a floor.
func Rework(r *repo.Repo, m *arch.Model, now time.Time) *arch.Rework {
	return rework(r, m.Holds, extensionsOf(m), now)
}

func rework(r *repo.Repo, known func(path string) bool, extensions []string, now time.Time) *arch.Rework {
	if !r.Git || len(extensions) == 0 {
		return nil
	}
	if shallow, err := r.Git_("rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(shallow) == "true" {
		return nil
	}
	since := fmt.Sprintf("--since=%d", now.Add(-Year).Unix())
	// Who wrote each commit is read apart from the patches: a message can
	// hold anything, a line that looks like a patch included.
	said, err := r.Git_("log", since, "--no-merges", "--format=%H%x00%aN%x00%aE%x00%B%x01")
	if err != nil {
		return nil
	}
	assisted := map[string]bool{}
	for _, entry := range strings.Split(said, "\x01") {
		if fields := strings.SplitN(strings.TrimLeft(entry, "\n"), "\x00", 4); len(fields) == 4 && Assisted(fields[1], fields[2], fields[3]) {
			assisted[fields[0]] = true
		}
	}
	// The names of files are asked for as they are, and the prefixes are
	// said, whatever the configuration of git gives them.
	args := []string{"-c", "core.quotepath=off", "log", since, "--no-merges", "--reverse", "-M", "--no-color", "--no-ext-diff", "--src-prefix=a/", "--dst-prefix=b/", "-U0", "-p",
		"--format=%x01%H %at", "--"}
	for _, ext := range extensions {
		args = append(args, "*"+ext)
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = r.Root
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	found := readRework(bufio.NewReaderSize(out, 1<<20), known, assisted, now)
	if cmd.Wait() != nil {
		return nil
	}
	return found
}

// born is when a line was written, and by what kind of commit.
type born struct {
	at       int64
	assisted bool
}

// written is what is known of a file: the lines written to it and still
// there, by what they say, and what was counted of them.
type written struct {
	lines map[uint64][]born
	// what assisted commits wrote, and the others
	assisted, others arch.Count
}

type change struct {
	file string
	line uint64
}

// readRework reads the output of git log as rework asks for it.
func readRework(in *bufio.Reader, known func(path string) bool, by map[string]bool, now time.Time) *arch.Rework {
	files := map[string]*written{}
	total := &arch.Rework{Files: map[string]arch.Count{}}
	limit := now.Add(-soon).Unix()
	var (
		at            int64
		assisted      bool
		inHunks       bool
		file, renamed string
		adds, dels    []change
	)
	state := func(name string) *written {
		w := files[name]
		if w == nil {
			w = &written{lines: map[uint64][]born{}}
			files[name] = w
		}
		return w
	}
	commit := func() {
		// What the commit removes and writes again was moved.
		back := map[uint64]int{}
		for _, a := range adds {
			back[a.line]++
		}
		kept := map[uint64]int{}
		for _, d := range dels {
			if back[d.line] > 0 {
				back[d.line]--
				kept[d.line]++
				continue
			}
			w := files[d.file]
			if w == nil {
				continue
			}
			stack := w.lines[d.line]
			if len(stack) == 0 {
				continue
			}
			b := stack[len(stack)-1]
			w.lines[d.line] = stack[:len(stack)-1]
			if b.at <= limit && at >= b.at && at-b.at <= int64(soon/time.Second) {
				if b.assisted {
					w.assisted.Rewritten++
				} else {
					w.others.Rewritten++
				}
			}
		}
		for _, a := range adds {
			if kept[a.line] > 0 {
				kept[a.line]--
				continue
			}
			w := state(a.file)
			w.lines[a.line] = append(w.lines[a.line], born{at, assisted})
			if at <= limit {
				if assisted {
					w.assisted.Written++
				} else {
					w.others.Written++
				}
			}
		}
		adds, dels = adds[:0], dels[:0]
	}
	for {
		line, err := in.ReadBytes('\n')
		if len(line) == 0 && err != nil {
			break
		}
		line = bytes.TrimRight(line, "\r\n")
		// A commit starts with a line no patch can hold: its hash and
		// when it was written.
		if len(line) > 0 && line[0] == 1 {
			commit()
			inHunks, file = false, ""
			at, assisted = 0, false
			if sha, when, ok := strings.Cut(string(line[1:]), " "); ok {
				at, _ = strconv.ParseInt(when, 10, 64)
				assisted = by[sha]
			}
			continue
		}
		switch {
		case bytes.HasPrefix(line, []byte("diff --git ")):
			inHunks, file, renamed = false, "", ""
		case inHunks:
			if file == "" || len(line) < 2 || line[0] != '+' && line[0] != '-' {
				continue
			}
			text := bytes.TrimSpace(line[1:])
			if !arch.Says(text) {
				continue
			}
			h := fnv.New64a()
			h.Write(text)
			if line[0] == '+' {
				adds = append(adds, change{file, h.Sum64()})
			} else {
				dels = append(dels, change{file, h.Sum64()})
			}
		case bytes.HasPrefix(line, []byte("@@ ")):
			inHunks = true
		case bytes.HasPrefix(line, []byte("rename from ")):
			renamed = diffPath(string(line[len("rename from "):]), "")
		case bytes.HasPrefix(line, []byte("rename to ")):
			// The file goes on under its new name, with what was written.
			to := diffPath(string(line[len("rename to "):]), "")
			if w := files[renamed]; w != nil && renamed != "" {
				delete(files, renamed)
				files[to] = w
			}
			file = to
		case bytes.HasPrefix(line, []byte("--- ")):
			if name := diffPath(string(line[4:]), "a/"); name != "" {
				file = name
			}
		case bytes.HasPrefix(line, []byte("+++ ")):
			if name := diffPath(string(line[4:]), "b/"); name != "" {
				file = name
			}
		}
	}
	commit()
	for name, w := range files {
		// Only the files asked about count: a year of patches also holds
		// tests, and data a program wrote.
		if w.assisted.Written+w.others.Written == 0 || !known(name) {
			continue
		}
		total.Files[name] = arch.Count{Written: w.assisted.Written + w.others.Written, Rewritten: w.assisted.Rewritten + w.others.Rewritten}
		total.Assisted.Written += w.assisted.Written
		total.Assisted.Rewritten += w.assisted.Rewritten
		total.Others.Written += w.others.Written
		total.Others.Rewritten += w.others.Rewritten
	}
	return total
}

// extensionsOf lists the extensions of the files of a model, so that git
// is only asked for the patches of code.
func extensionsOf(m *arch.Model) []string {
	seen := map[string]bool{}
	for _, f := range m.Files {
		if ext := path.Ext(f.Path); ext != "" {
			seen[ext] = true
		}
	}
	list := make([]string, 0, len(seen))
	for ext := range seen {
		list = append(list, ext)
	}
	sort.Strings(list)
	return list
}
