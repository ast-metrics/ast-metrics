package review

import (
	"encoding/json"

	requirement "github.com/ast-metrics/ast-metrics/internal/analyzer/requirement"
)

// JSON renders the full, uncapped machine-readable report.
func (r *Result) JSON() (string, error) {
	out, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out) + "\n", nil
}

// ToRuleOutcomes converts regressions so they can feed the existing SARIF
// generator. Improvements are not exported to SARIF.
func (r *Result) ToRuleOutcomes() []requirement.RuleOutcome {
	outcomes := make([]requirement.RuleOutcome, 0, len(r.Regressions))
	for _, f := range r.Regressions {
		message := f.Message
		if f.Subject != "" {
			message = f.Subject + ": " + message
		}
		outcomes = append(outcomes, requirement.RuleOutcome{
			Severity: sarifSeverity(f.Severity),
			Rule:     f.Rule,
			Message:  message,
			File:     f.File,
			Line:     f.Line,
		})
	}
	for _, path := range r.ParseErrors {
		outcomes = append(outcomes, requirement.RuleOutcome{
			Severity: requirement.SeverityLow, Rule: "review.parse-error", File: path,
			Message: "Incomplete analysis. Check the file syntax and rerun the review.",
		})
	}
	return outcomes
}

func sarifSeverity(s Severity) requirement.Severity {
	switch s {
	case SeverityHigh:
		return requirement.SeverityHigh
	case SeverityMedium:
		return requirement.SeverityMedium
	default:
		return requirement.SeverityLow
	}
}
