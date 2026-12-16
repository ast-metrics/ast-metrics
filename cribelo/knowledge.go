package cribelo

import (
	"bufio"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Lines nobody changed for years, written by people who no longer commit,
// are lines whose reasons nobody around may remember: the diff shows what
// replaces them, not why they were there. Git blame tells, for the lines a
// change modifies or deletes, when they were last changed and by whom; one
// git log tells who committed lately. The fact speaks of the code: it names
// no one, and says nothing of whoever writes the change.
const (
	// knowledgeStale is the age from which the lines a change rewrites are
	// old: none of them was changed since.
	knowledgeStale int64 = 365 * 24 * 3600
	// knowledgeWindow is the span in which an author who committed still
	// counts as around.
	knowledgeWindow int64 = 365 * 24 * 3600
	// knowledgeMaxFiles bounds the blame calls of one plan.
	knowledgeMaxFiles = 8
	// knowledgeMinLines is the number of old lines from which the fact is
	// stated: two lines of glue are not knowledge.
	knowledgeMinLines = 3
)

// blamedLine is one line of the base a change modifies or deletes.
type blamedLine struct {
	time   int64
	author string
}

// knowledgeFacts states, for the files to read, that the lines the change
// rewrites had not changed for a year or more and that none of their
// authors committed in the past year.
func knowledgeFacts(repo *Repo, baseSha string, files []FileReport, changes map[string]Change, now int64) []Fact {
	if repo == nil || baseSha == "" {
		return nil
	}
	type ask struct {
		path, oldPath string
		ranges        [][2]int
		weight        int
	}
	var asks []ask
	for _, f := range files {
		c, ok := changes[f.Path]
		if !f.Read || f.Test || !ok || c.Status == 'A' {
			continue
		}
		a := ask{path: f.Path, oldPath: f.Path, weight: f.ToRead}
		if c.OldPath != "" {
			a.oldPath = c.OldPath
		}
		for _, h := range c.Hunks {
			if len(h.Removed) > 0 && h.OldEnd >= h.OldStart && h.OldStart > 0 {
				a.ranges = append(a.ranges, [2]int{h.OldStart, h.OldEnd})
			}
		}
		if len(a.ranges) > 0 {
			asks = append(asks, a)
		}
	}
	if len(asks) == 0 {
		return nil
	}
	sort.SliceStable(asks, func(i, j int) bool { return asks[i].weight > asks[j].weight })
	if len(asks) > knowledgeMaxFiles {
		asks = asks[:knowledgeMaxFiles]
	}

	active, err := repo.activeAuthors(baseSha, now-knowledgeWindow)
	if err != nil {
		return nil
	}
	results := make([][]blamedLine, len(asks))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, a := range asks {
		wg.Add(1)
		slots <- struct{}{}
		go func(i int, path string, ranges [][2]int) {
			defer wg.Done()
			defer func() { <-slots }()
			results[i] = repo.blameLines(baseSha, path, ranges)
		}(i, a.oldPath, a.ranges)
	}
	wg.Wait()

	var facts []Fact
	for i, a := range asks {
		if text, ok := knowledgeText(results[i], active, now); ok {
			facts = append(facts, newFact(FactKnowledge, a.path, nil, text))
		}
	}
	return facts
}

// knowledgeText words the fact for the blamed lines of one file, when they
// are old enough and their authors gone.
func knowledgeText(lines []blamedLine, active map[string]bool, now int64) (string, bool) {
	if len(lines) < knowledgeMinLines {
		return "", false
	}
	var newest int64
	authors := map[string]bool{}
	for _, l := range lines {
		if l.time > newest {
			newest = l.time
		}
		authors[l.author] = true
	}
	if now-newest < knowledgeStale {
		return "", false
	}
	for a := range authors {
		if active[a] {
			return "", false
		}
	}
	years := int((now - newest) / (365 * 24 * 3600))
	who := "their author has not committed"
	if len(authors) > 1 {
		who = fmt.Sprintf("none of their %d authors has committed", len(authors))
	}
	return fmt.Sprintf("the %d lines this change rewrites had not changed for %d %s, and %s in the past year",
		len(lines), years, Plural(years, "year"), who), true
}

// activeAuthors lists the author emails of the commits made since a time.
func (r *Repo) activeAuthors(ref string, since int64) (map[string]bool, error) {
	out, err := r.git("log", ref, "--format=%aE", "--since="+time.Unix(since, 0).UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	active := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if line = strings.ToLower(strings.TrimSpace(line)); line != "" {
			active[line] = true
		}
	}
	return active, nil
}

// blameLines blames line ranges of a file at a commit, whitespace ignored,
// leaving out blank and comment lines.
func (r *Repo) blameLines(ref, path string, ranges [][2]int) []blamedLine {
	args := []string{"blame", "--porcelain", "-w"}
	for _, rg := range ranges {
		args = append(args, "-L", strconv.Itoa(rg[0])+","+strconv.Itoa(rg[1]))
	}
	args = append(args, ref, "--", path)
	out, err := r.git(args...)
	if err != nil {
		return nil
	}
	return parseBlameAuthors(out)
}

// parseBlameAuthors reads git blame --porcelain: the committer time and the
// author email of each line.
func parseBlameAuthors(out string) []blamedLine {
	var lines []blamedLine
	times := map[string]int64{}
	mails := map[string]string{}
	commit := ""
	scanner := bufio.NewScanner(strings.NewReader(out))
	scanner.Buffer(make([]byte, 1<<20), 1<<24)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "\t"):
			text := strings.TrimSpace(line[1:])
			if commit != "" && text != "" && !isCommentLine(text) {
				lines = append(lines, blamedLine{time: times[commit], author: mails[commit]})
			}
		case strings.HasPrefix(line, "committer-time "):
			t, _ := strconv.ParseInt(strings.TrimPrefix(line, "committer-time "), 10, 64)
			times[commit] = t
		case strings.HasPrefix(line, "author-mail "):
			mail := strings.TrimPrefix(line, "author-mail ")
			mails[commit] = strings.ToLower(strings.Trim(mail, "<>"))
		default:
			if fields := strings.Fields(line); len(fields) >= 3 && len(fields[0]) == 40 && isHex(fields[0]) {
				commit = fields[0]
			}
		}
	}
	return lines
}
