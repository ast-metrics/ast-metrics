package architecture

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Stale is a path the instructions written for a coding assistant name and
// the project does not hold.
type Stale = arch.Stale

// instructed tells the files assistants read their instructions from.
func instructed(name string) bool {
	switch base := path.Base(name); {
	case base == "CLAUDE.md", base == "AGENTS.md", base == "GEMINI.md", base == ".cursorrules", base == ".windsurfrules", base == "copilot-instructions.md":
		return true
	case strings.HasPrefix(name, ".cursor/rules/"), strings.HasPrefix(name, ".github/instructions/"), strings.HasPrefix(name, ".claude/rules/"):
		return strings.HasSuffix(base, ".md") || strings.HasSuffix(base, ".mdc")
	}
	return false
}

// Instructions reads the instruction files of a repository and returns the
// paths they name that are not there. Only what is written as code, between
// backquotes, and starts with a directory or a file the project has is
// taken for a path of the project: the rest is commands, examples, and
// paths of other places.
func Instructions(r *repo.Repo) []Stale {
	if !r.Git {
		return nil
	}
	out, err := r.Git_("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil
	}
	var found []Stale
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(r.Root, filepath.FromSlash(rel)))
		return err == nil
	}
	for _, name := range strings.Split(out, "\x00") {
		if name == "" || !instructed(name) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(name)))
		if err != nil {
			continue
		}
		fenced := false
		for number, line := range strings.Split(string(content), "\n") {
			// A block of code is an example or a command, not a pointer.
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			spans := strings.Split(line, "`")
			for i := 1; i < len(spans); i += 2 {
				if i == len(spans)-1 {
					break // an opening backquote with no closing one
				}
				named := pathIn(spans[i])
				if named == "" {
					continue
				}
				// A path is written from the root of the project, or from
				// the directory of the file that names it.
				here := path.Join(path.Dir(name), named)
				first := strings.SplitN(named, "/", 2)[0]
				switch {
				case exists(named) || exists(here):
				case symbolIn(named, exists):
					// internal/billing/money.Round names a function of a
					// package that is there, not a file.
				case !exists(first) && !exists(path.Join(path.Dir(name), first)):
					// It starts nowhere in the project: not one of its paths.
				default:
					// What git ignores is built or installed, and may well
					// not be there yet.
					if _, err := r.Git_("check-ignore", "-q", named); err == nil {
						continue
					}
					found = append(found, Stale{File: name, Line: number + 1, Path: named})
				}
			}
		}
	}
	sort.Slice(found, func(a, b int) bool {
		if found[a].File != found[b].File {
			return found[a].File < found[b].File
		}
		return found[a].Line < found[b].Line
	})
	return found
}

// symbolIn tells a name qualified by the directory of its package, the
// way Go writes them: the directory is there, and what follows the dot
// is no file of it.
func symbolIn(named string, exists func(string) bool) bool {
	slash := strings.LastIndex(named, "/")
	dot := strings.Index(named[slash+1:], ".")
	if dot <= 0 {
		return false
	}
	dir := named[:slash+1+dot]
	return exists(dir) && !strings.ContainsAny(named[slash+1+dot+1:], "/") && isIdentifier(named[slash+1+dot+1:])
}

// isIdentifier tells a name of code from the extension of a file: it
// starts with a capital, as what Go exports does.
func isIdentifier(name string) bool {
	if name == "" || name[0] < 'A' || name[0] > 'Z' {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

// pathIn returns the path a span of code names, empty when it is something
// else: a command, a pattern, a URL, a namespace.
func pathIn(span string) string {
	span = strings.TrimSpace(span)
	if !strings.Contains(span, "/") || strings.Contains(span, "://") {
		return ""
	}
	span = strings.TrimPrefix(span, "./")
	// file.go:12 and file.go:12-40 point at lines of the file.
	if cut := strings.IndexByte(span, ':'); cut > 0 {
		for _, c := range span[cut+1:] {
			if (c < '0' || c > '9') && c != '-' && c != ':' {
				return ""
			}
		}
		span = span[:cut]
	}
	span = strings.TrimSuffix(span, "/")
	if span == "" {
		return ""
	}
	for i, c := range span {
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
		if !letter && c != '/' && c != '.' && c != '-' || i == 0 && !letter && c != '.' {
			return ""
		}
	}
	if strings.Contains(span, "..") || strings.Contains(span, "//") {
		return ""
	}
	return span
}
