package review

import (
	"fmt"
	"strings"
)

// ValidateGate refuses a fail-on level that is not one. A misspelled level
// would otherwise let every regression through.
func ValidateGate(level string) error {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "", "never", "any", "low", "medium", "high":
		return nil
	}
	return fmt.Errorf("unknown fail-on level %q: expected high, medium, any or never", level)
}

// EvaluateGate gives blocking regressions precedence over incomplete analysis.
// level is one of "high", "medium", "any" (alias of "low"), "never".
func (r *Result) EvaluateGate(level string) string {
	failed := false
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "high":
		failed = r.HasRegressionAtLeast(SeverityHigh)
	case "medium":
		failed = r.HasRegressionAtLeast(SeverityMedium)
	case "any", "low":
		failed = r.HasRegressionAtLeast(SeverityLow)
	case "", "never":
		failed = false
	}
	if failed {
		return "failed"
	}
	if len(r.ParseErrors) > 0 {
		return "incomplete"
	}
	return "passed"
}
