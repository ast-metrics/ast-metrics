package arch

import (
	"bytes"
	"hash/fnv"
	"sort"
)

// A copy is told the way clone detectors tell it: a run of lines that
// exists in two places once blanks, comments and layout are set aside.
const (
	// copyWindow is the shortest run that counts, in lines that say
	// something, and copyWeight the least it must hold in characters: six
	// closing braces are not a copy.
	copyWindow = 6
	copyWeight = 150
	// copySpread is the number of places from which a run is taken for
	// boilerplate: it still counts as copied, but ties no two components.
	copySpread = 12
)

type spot struct {
	file int32
	line int32 // index among the lines of the file that say something
}

// Twin is a component that holds copies of another's code.
type Twin struct {
	With  int `json:"with"`
	Lines int `json:"lines"`
}

// importing are the words a line that only brings a name in starts with:
// two files that import the same things have copied nothing.
var importing = [][]byte{[]byte("import "), []byte("from "), []byte("use "), []byte("using "), []byte("#include"), []byte("require"), []byte("package "), []byte("namespace "), []byte("extern crate"), []byte("mod "), []byte("export * from"), []byte("export {")}

// says tells whether a trimmed line carries code worth comparing.
func says(line []byte) bool {
	if len(line) < 2 {
		return false
	}
	switch {
	case bytes.HasPrefix(line, []byte("//")), bytes.HasPrefix(line, []byte("#")) && !bytes.HasPrefix(line, []byte("#[")), bytes.HasPrefix(line, []byte("*")), bytes.HasPrefix(line, []byte("/*")), bytes.HasPrefix(line, []byte(`"""`)), bytes.HasPrefix(line, []byte("<!--")):
		return false
	}
	for _, word := range importing {
		if bytes.HasPrefix(line, word) {
			return false
		}
	}
	if quoted(line) {
		return false
	}
	letters := 0
	for _, c := range line {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			letters++
		}
	}
	// A brace, a lone keyword: nothing that tells one piece of code from
	// another.
	return letters >= 4
}

// quoted tells a line that holds one string and nothing else, but for a
// name before it and a comma after: a line of an import block (Go's
// `alias "path"`), or of a list of words. Two files that import the same
// packages have copied nothing.
func quoted(line []byte) bool {
	line = bytes.TrimSuffix(line, []byte(","))
	if len(line) < 2 {
		return false
	}
	q := line[len(line)-1]
	if q != '"' && q != '\'' && q != '`' {
		return false
	}
	open := bytes.IndexByte(line, q)
	if open == len(line)-1 || bytes.IndexByte(line[open+1:len(line)-1], q) >= 0 {
		return false
	}
	for _, c := range line[:open] {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == ' ') {
			return false
		}
	}
	return true
}

// ReadCopies searches the files of a model for code that exists in more
// than one place. source gives the content of a file, nil when it cannot
// be read.
func (m *Model) ReadCopies(source func(path string) []byte) {
	n := len(m.Files)
	m.telling = make([]int, n)
	m.copied = make([]int, n)
	m.numbers = make([][]int32, n)
	// Most runs of lines exist once: the first place of each is kept in
	// one map, and a list only for those met again.
	first := map[uint64]spot{}
	seen := map[uint64][]spot{}
	for i, f := range m.Files {
		content := source(f.Path)
		if content == nil {
			continue
		}
		var kept [][]byte
		var numbers []int32
		for number, line := range bytes.Split(content, []byte("\n")) {
			if line = bytes.TrimSpace(line); says(line) {
				kept = append(kept, bytes.Join(bytes.Fields(line), []byte(" ")))
				numbers = append(numbers, int32(number+1))
			}
		}
		m.numbers[i] = numbers
		m.telling[i] = len(kept)
		for at := 0; at+copyWindow <= len(kept); at++ {
			h := fnv.New64a()
			weight, differ := 0, 0
			for k, line := range kept[at : at+copyWindow] {
				h.Write(line)
				h.Write([]byte{'\n'})
				weight += len(line)
				if k > 0 && !bytes.Equal(line, kept[at+k-1]) {
					differ++
				}
			}
			// A line written over and over, a table of zeros, is a copy
			// of nothing: the run has to say at least three things.
			if weight < copyWeight || differ < 2 {
				continue
			}
			key, here := h.Sum64(), spot{int32(i), int32(at)}
			if spots, again := seen[key]; again {
				seen[key] = append(spots, here)
			} else if before, met := first[key]; met {
				seen[key] = []spot{before, here}
			} else {
				first[key] = here
			}
		}
	}
	first = nil
	marked := make([][]bool, n)
	for _, spots := range seen {
		if len(spots) < 2 {
			continue
		}
		// A run that overlaps itself in one file, a line repeated many
		// times, is not a copy of anything.
		apart := false
		for _, s := range spots[1:] {
			if s.file != spots[0].file || s.line >= spots[0].line+copyWindow || spots[0].line >= s.line+copyWindow {
				apart = true
				break
			}
		}
		if !apart {
			continue
		}
		for _, s := range spots {
			if marked[s.file] == nil {
				marked[s.file] = make([]bool, m.telling[s.file])
			}
			for k := int32(0); k < copyWindow; k++ {
				marked[s.file][s.line+k] = true
			}
		}
		if len(spots) <= copySpread {
			m.runs = append(m.runs, spots)
		}
	}
	m.twice = marked
	for i, of := range marked {
		for _, is := range of {
			if is {
				m.copied[i]++
			}
		}
	}
	// A map is walked in no order: the runs are sorted so that two readings
	// of the same code say the same.
	sort.Slice(m.runs, func(a, b int) bool {
		x, y := m.runs[a][0], m.runs[b][0]
		if x.file != y.file {
			return x.file < y.file
		}
		return x.line < y.line
	})
}

// Copied is the share of the code of a model, in percent, that exists in
// more than one place; -1 when it was not searched.
func (m *Model) Copied() float64 {
	if m.telling == nil {
		return -1
	}
	all, twice := 0, 0
	for i := range m.Files {
		all += m.telling[i]
		twice += m.copied[i]
	}
	if all == 0 {
		return 0
	}
	return 100 * float64(twice) / float64(all)
}

// copies adds to the portraits of a view what its components hold twice,
// and with whom they share it.
func (v *View) copies(portraits []Portrait) {
	m := v.model
	if m == nil || m.telling == nil {
		return
	}
	all := make([]int, len(v.Nodes))
	for i := range m.Files {
		if o := v.owner[i]; o >= 0 {
			all[o] += m.telling[i]
			portraits[o].CopiedLines += m.copied[i]
		}
	}
	for o := range portraits {
		if all[o] > 0 {
			portraits[o].Copied = (100*portraits[o].CopiedLines + all[o]/2) / all[o]
		}
	}
	// The lines two components share: those of the first that a run ties
	// to the second.
	shared := map[[2]int]map[spot]bool{}
	for _, spots := range m.runs {
		for _, a := range spots {
			for _, b := range spots {
				x, y := v.owner[a.file], v.owner[b.file]
				if x < 0 || y < 0 || x >= y {
					continue
				}
				pair := [2]int{x, y}
				if shared[pair] == nil {
					shared[pair] = map[spot]bool{}
				}
				for k := int32(0); k < copyWindow; k++ {
					shared[pair][spot{a.file, a.line + k}] = true
				}
			}
		}
	}
	for pair, lines := range shared {
		portraits[pair[0]].Twins = append(portraits[pair[0]].Twins, Twin{With: pair[1], Lines: len(lines)})
		portraits[pair[1]].Twins = append(portraits[pair[1]].Twins, Twin{With: pair[0], Lines: len(lines)})
	}
	for o := range portraits {
		t := portraits[o].Twins
		sort.Slice(t, func(a, b int) bool {
			if t[a].Lines != t[b].Lines {
				return t[a].Lines > t[b].Lines
			}
			return t[a].With < t[b].With
		})
		if len(t) > togetherLimit {
			portraits[o].Twins = t[:togetherLimit]
		}
	}
}

// Paste is code written in one place that exists in another.
type Paste struct {
	// File holds the code, from Line on, over Lines lines that say
	// something.
	File  string `json:"file"`
	Line  int    `json:"line"`
	Lines int    `json:"lines"`
	// In is the file that held it already, At the line it starts on there.
	In string `json:"in"`
	At int    `json:"at"`
}

// Pasted tells, among the lines just written, those that exist elsewhere.
// added says whether a line of a file, numbered from 1, was just written.
// The longest come first.
func (m *Model) Pasted(added func(path string, line int) bool) []Paste {
	fresh := func(s spot) bool {
		path, numbers := m.Files[s.file].Path, m.numbers[s.file]
		for k := s.line; k < s.line+copyWindow; k++ {
			if !added(path, int(numbers[k])) {
				return false
			}
		}
		return true
	}
	type pair struct{ here, there spot }
	var pairs []pair
	for _, spots := range m.runs {
		for _, here := range spots {
			if !fresh(here) {
				continue
			}
			// What it copies is, by choice, code that was there before, in
			// another file.
			var there *spot
			rank := -1
			for i, other := range spots {
				if other == here || other.file == here.file && other.line < here.line+copyWindow && here.line < other.line+copyWindow {
					continue
				}
				r := 0
				if !fresh(other) {
					r += 2
				}
				if other.file != here.file {
					r++
				}
				if r > rank {
					rank, there = r, &spots[i]
				}
			}
			// Two copies written in the same change are told once, from
			// the second.
			if there != nil && (rank >= 2 || there.file < here.file || there.file == here.file && there.line < here.line) {
				pairs = append(pairs, pair{here, *there})
			}
		}
	}
	sort.Slice(pairs, func(a, b int) bool {
		x, y := pairs[a], pairs[b]
		if x.here.file != y.here.file {
			return x.here.file < y.here.file
		}
		if x.here.line != y.here.line {
			return x.here.line < y.here.line
		}
		if x.there.file != y.there.file {
			return x.there.file < y.there.file
		}
		return x.there.line < y.there.line
	})
	// Windows that follow each other on both sides are one paste. A window
	// that goes on from one already told is not told again.
	var found []Paste
	type open struct {
		last pair
		at   int
	}
	var going []open
	for _, p := range pairs {
		joined := false
		var still []open
		for _, g := range going {
			if g.last.here.file != p.here.file || g.last.here.line+1 < p.here.line {
				continue
			}
			if !joined && g.last.here.line+1 == p.here.line && g.last.there.file == p.there.file && g.last.there.line+1 == p.there.line {
				found[g.at].Lines++
				g.last, joined = p, true
			}
			still = append(still, g)
		}
		going = still
		if joined {
			continue
		}
		covered := false
		for _, g := range going {
			if g.last.here.line == p.here.line {
				covered = true
			}
		}
		if covered {
			continue
		}
		found = append(found, Paste{
			File: m.Files[p.here.file].Path, Line: int(m.numbers[p.here.file][p.here.line]), Lines: copyWindow,
			In: m.Files[p.there.file].Path, At: int(m.numbers[p.there.file][p.there.line]),
		})
		going = append(going, open{p, len(found) - 1})
	}
	// Two pastes of the same lines, from two places, are told once: the
	// longest.
	sort.SliceStable(found, func(a, b int) bool { return found[a].Lines > found[b].Lines })
	taken := map[string][][2]int{}
	kept := found[:0]
	for _, f := range found {
		overlaps := false
		for _, span := range taken[f.File] {
			if f.Line <= span[1] && span[0] <= f.Line+f.Lines-1 {
				overlaps = true
			}
		}
		if !overlaps {
			taken[f.File] = append(taken[f.File], [2]int{f.Line, f.Line + f.Lines - 1})
			kept = append(kept, f)
		}
	}
	return kept
}

// CopiedLines names, per file, the lines that exist elsewhere too.
func (m *Model) CopiedLines() map[string][]int {
	found := map[string][]int{}
	for i, of := range m.twice {
		for k, is := range of {
			if is {
				found[m.Files[i].Path] = append(found[m.Files[i].Path], int(m.numbers[i][k]))
			}
		}
	}
	return found
}

// Says tells whether a line, trimmed, says something: more than a brace, a
// comment or an import.
func Says(line []byte) bool { return says(line) }
