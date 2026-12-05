package cribelo

import (
	"regexp"
	"strings"
)

var (
	rubySectionVisibility = regexp.MustCompile(`^(private|protected|public)(\s*#.*)?$`)
	rubyInlineVisDef      = regexp.MustCompile(`^(private|protected|public)\s+def\b`)
	rubyClassLevelNoise   = regexp.MustCompile(`^(attr_(reader|writer|accessor)|include|extend|prepend|alias(_method)?)\b`)
	// Endless `def f = 1` spaces around =; setters are `def x=` / `def x=(v)`.
	rubyDefName          = regexp.MustCompile(`^(?:(?:private|protected|public)\s+)?def\s+(?:self\.)?(\S+?)(?:\s*\(|\s+=|$)`)
	rubySymbolVisibility = regexp.MustCompile(`^(private|protected)\s+:`)
)

// expandRubyDeclaration includes a preceding visibility section
// (private/protected/public) when it governs the method, and a following
// `private :name` / `protected :name` symbol list that names it.
func expandRubyDeclaration(lines []string, start int, line string) string {
	idx := start - 1
	if idx < 0 || idx >= len(lines) {
		return line
	}
	defIndent := leadingIndent(lines[idx])
	for i := idx - 1; i >= 0; i-- {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := leadingIndent(raw)
		if rubySectionVisibility.MatchString(trimmed) && indent <= defIndent {
			return raw + "\n" + line
		}
		if indent > defIndent {
			continue
		}
		if indent < defIndent {
			break
		}
		if strings.HasPrefix(trimmed, "class ") || strings.HasPrefix(trimmed, "module ") {
			break
		}
		if trimmed == "end" || strings.HasPrefix(trimmed, "def ") || rubyInlineVisDef.MatchString(trimmed) || rubyClassLevelNoise.MatchString(trimmed) {
			continue
		}
		break
	}
	if method := rubyMethodName(line); method != "" {
		if vis := rubySymbolVisibilityAfter(lines, start, method); vis != "" {
			return vis + "\n" + line
		}
	}
	return line
}

func rubyMethodName(defLine string) string {
	trimmed := strings.TrimSpace(defLine)
	m := rubyDefName.FindStringSubmatch(trimmed)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// rubySymbolVisibilityAfter finds `private :name` / `protected :name` after a
// def that hides that method without a sticky visibility section.
func rubySymbolVisibilityAfter(lines []string, defStart int, method string) string {
	if method == "" {
		return ""
	}
	for i := defStart; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if i+1 != defStart {
			if strings.HasPrefix(trimmed, "def ") || rubyInlineVisDef.MatchString(trimmed) {
				return ""
			}
			if strings.HasPrefix(trimmed, "class ") || strings.HasPrefix(trimmed, "module ") {
				return ""
			}
		}
		if !rubySymbolVisibility.MatchString(trimmed) {
			continue
		}
		if rubySymbolListIncludes(trimmed, method) {
			return lines[i]
		}
	}
	return ""
}

func rubySymbolListIncludes(visibilityLine, method string) bool {
	// private :foo, :bar  /  protected :"foo="  /  private :<=>
	rest := visibilityLine
	if i := strings.Index(rest, ":"); i >= 0 {
		rest = rest[i:]
	} else {
		return false
	}
	for _, part := range strings.Split(rest, ",") {
		part = strings.TrimSpace(part)
		part = strings.TrimPrefix(part, ":")
		part = strings.Trim(part, `"'`)
		if part == method {
			return true
		}
	}
	return false
}

func leadingIndent(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' || r == '\t' {
			n++
			continue
		}
		break
	}
	return n
}
