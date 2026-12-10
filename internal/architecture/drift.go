package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// signature is the sentence the rules written for a coding assistant
// start with: where it stands, the rules were pasted.
const signature = "they were read from its imports by `ast-metrics`"

// Drift finds the architecture rules pasted in the instructions of a
// repository and tells what the code has done since: the components that
// changed band, those the rules do not know, and the dependencies against
// the layers that were not there. Rules pasted once describe the code of
// that day, and an assistant goes on following them.
func Drift(r *repo.Repo, rules string) []arch.Drift {
	if !r.Git || rules == "" {
		return nil
	}
	out, err := r.Git_("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil
	}
	now := readRules(strings.Split(rules, "\n"))
	var found []arch.Drift
	for _, name := range strings.Split(out, "\x00") {
		if name == "" || !instructed(name) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(name)))
		if err != nil {
			continue
		}
		lines := strings.Split(string(content), "\n")
		for number, line := range lines {
			if !strings.Contains(line, signature) {
				continue
			}
			if changes := now.since(readRules(lines[number:])); len(changes) > 0 {
				found = append(found, arch.Drift{File: name, Line: number + 1, Changes: changes})
			}
			break
		}
	}
	return found
}

// said is what a set of rules says: the band of each component, and the
// dependencies it lists as running against the layers.
type said struct {
	band       map[string]string
	exceptions map[string]bool
}

// bands are the names the rules give the bands, as they are written.
var bands = []string{"Entry points", "Features", "Shared", "Core", "Foundations"}

// readRules reads rules from their first line to the next title.
func readRules(lines []string) said {
	s := said{band: map[string]string{}, exceptions: map[string]bool{}}
	for i, line := range lines {
		// The rules end with their last paragraph: what is written under
		// them is the reader's own, title or not.
		if i > 0 && strings.HasPrefix(line, "#") || strings.HasPrefix(line, "Before you call a change done") {
			break
		}
		names := quotedIn(line)
		for k, name := range names {
			// The files at the root were once written *.
			if name == "*" {
				names[k] = "./*"
			}
		}
		switch {
		case strings.HasPrefix(line, "- **"):
			for _, band := range bands {
				if strings.HasPrefix(line, "- **"+band+"**") {
					for _, name := range names {
						s.band[name] = band
					}
				}
			}
		case strings.Contains(line, "connected to none of the others"):
			for _, name := range names {
				s.band[name] = "apart"
			}
		case strings.HasPrefix(line, "- `") && strings.Contains(line, "` imports `") && len(names) >= 2:
			s.exceptions[names[0]+"\x00"+names[1]] = true
		}
	}
	return s
}

// quotedIn lists what a line writes between backquotes.
func quotedIn(line string) []string {
	spans := strings.Split(line, "`")
	var names []string
	for i := 1; i+1 < len(spans); i += 2 {
		names = append(names, spans[i])
	}
	return names
}

// since tells what changed from older rules to these.
func (now said) since(then said) []string {
	if len(then.band) == 0 {
		return nil
	}
	var changes []string
	for name, band := range now.band {
		switch was, known := then.band[name]; {
		case !known:
			changes = append(changes, fmt.Sprintf("`%s` is not in them: it is among the %s now", name, strings.ToLower(band)))
		case was != band:
			changes = append(changes, fmt.Sprintf("`%s` went from the %s to the %s", name, strings.ToLower(was), strings.ToLower(band)))
		}
	}
	for name := range then.band {
		if _, still := now.band[name]; !still {
			changes = append(changes, fmt.Sprintf("`%s` is no longer a component", name))
		}
	}
	for pair := range now.exceptions {
		if !then.exceptions[pair] {
			from, to, _ := strings.Cut(pair, "\x00")
			changes = append(changes, fmt.Sprintf("`%s` now imports `%s`, against the layers", from, to))
		}
	}
	for pair := range then.exceptions {
		if !now.exceptions[pair] {
			from, to, _ := strings.Cut(pair, "\x00")
			changes = append(changes, fmt.Sprintf("`%s` no longer imports `%s` against the layers", from, to))
		}
	}
	sort.Strings(changes)
	return changes
}
