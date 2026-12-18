package command

import (
	"fmt"
	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/review"
	log "github.com/sirupsen/logrus"
)

// architectureFindings reads what the change did to the architecture since
// a revision: the cycles it closed or opened between components, and the
// lines it wrote that existed already. It says nothing when the
// architecture cannot be read.
func architectureFindings(path, since string) []review.Finding {
	change, err := architecture.Check(path, since)
	if err != nil {
		log.Debugf("architecture left out of the review: %v", err)
		return nil
	}
	var findings []review.Finding
	for _, fact := range change.Facts {
		file := ""
		if len(fact.Samples) > 0 {
			file = fact.Samples[0][0]
		}
		switch fact.Kind {
		case arch.Cycle:
			message := fmt.Sprintf("%s now imports %s, which already depends on it: a cycle between two components", fact.From, fact.To)
			var cyclePath []string
			if len(fact.Path) > 1 {
				cyclePath = append([]string{fact.From}, fact.Path...)
				message += " (the way back: " + strings.Join(fact.Path, " → ") + ")"
			}
			findings = append(findings, review.Finding{
				Kind: review.KindRegression, Severity: review.SeverityMedium, Rule: "architecture.cycle", File: file, Subject: fact.From,
				CyclePath: cyclePath, Message: message, Suggestion: "Move the code both sides need to where both can import it, rather than keep the import.",
				Before: float64(change.Before), After: float64(change.After),
			})
		case arch.Untangled:
			findings = append(findings, review.Finding{
				Kind: review.KindImprovement, Severity: review.SeverityLow, Rule: "architecture.cycle", File: fact.From, Subject: fact.From,
				Message: fmt.Sprintf("%s no longer imports %s: a cycle between two components is gone", fact.From, fact.To),
				Before:  float64(change.Before), After: float64(change.After),
			})
		}
	}
	for i, paste := range change.Copies {
		// The longest come first: past ten, the review says enough.
		if i == 10 {
			break
		}
		findings = append(findings, review.Finding{
			Kind: review.KindRegression, Severity: review.SeverityLow, Rule: "architecture.copy", File: paste.File, Line: paste.Line,
			Message:    fmt.Sprintf("%d lines written here already exist in %s:%d", paste.Lines, paste.In, paste.At),
			Suggestion: "Call what is there, or move it to a place both can import, rather than keep a copy.",
			After:      float64(paste.Lines),
		})
	}
	return findings
}
