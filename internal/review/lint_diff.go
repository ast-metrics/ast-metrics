package review

import (
	"path/filepath"
	"regexp"
	"strings"

	requirement "github.com/ast-metrics/ast-metrics/internal/analyzer/requirement"
)

var digitsPattern = regexp.MustCompile(`\d+(\.\d+)?`)

// DiffLint keeps only the requirement violations introduced by head: a
// violation already present in base is existing debt and is not reported.
// Matching ignores numeric values so that a metric drifting from 60 to 62
// on an already-failing rule is not flagged as new.
func DiffLint(headOutcomes []requirement.RuleOutcome, baseOutcomes []requirement.RuleOutcome, headRoot string, baseRoot string) []Finding {
	existing := map[string]bool{}
	for _, out := range baseOutcomes {
		existing[lintKey(out, baseRoot)] = true
	}

	findings := []Finding{}
	for _, out := range headOutcomes {
		if existing[lintKey(out, headRoot)] {
			continue
		}
		findings = append(findings, Finding{
			Kind:     KindRegression,
			Severity: lintSeverity(out.Severity),
			Rule:     "new-violation:" + out.Rule,
			File:     relativize(out.File, headRoot),
			Line:     out.Line,
			Message:  withoutRoot(out.Message, headRoot),
		})
	}
	return findings
}

func lintKey(out requirement.RuleOutcome, root string) string {
	// The root goes first: the one of the base is a temporary directory, with
	// digits in its name.
	normalized := digitsPattern.ReplaceAllString(withoutRoot(out.Message, root), "#")
	return out.Rule + "\x00" + relativize(out.File, root) + "\x00" + normalized
}

// withoutRoot neutralizes the absolute paths a message embeds, so that the same
// violation reads the same in both versions.
func withoutRoot(message string, root string) string {
	if root == "" {
		return message
	}
	root = strings.TrimRight(root, `/\`)
	for _, spelled := range []string{root, filepath.FromSlash(root), filepath.ToSlash(root)} {
		for _, separator := range []string{"/", string(filepath.Separator)} {
			message = strings.ReplaceAll(message, spelled+separator, "")
		}
	}
	return message
}

func lintSeverity(s requirement.Severity) Severity {
	switch s {
	case requirement.SeverityHigh:
		return SeverityHigh
	case requirement.SeverityMedium:
		return SeverityMedium
	default:
		return SeverityLow
	}
}
