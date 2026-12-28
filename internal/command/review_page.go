package command

import (
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/review"
)

// findingsPage gives the change page what the terminal says, all of it, the
// file with the worst problem first.
func findingsPage(result *review.Result) *architecture.Findings {
	page := &architecture.Findings{
		Headline: result.Headline(), Stats: result.FileCounts(), Total: len(result.Regressions),
		High: result.Summary.High, Medium: result.Summary.Medium, Low: result.Summary.Low,
		ParseErrors: result.ParseErrors,
	}
	index := map[string]int{}
	for _, f := range result.Regressions {
		i, known := index[f.File]
		if !known {
			i = len(page.Files)
			index[f.File] = i
			page.Files = append(page.Files, architecture.FileFindings{File: f.File})
		}
		page.Files[i].Findings = append(page.Files[i].Findings, pageFinding(f))
	}
	for _, f := range result.Improvements {
		page.Improvements = append(page.Improvements, pageFinding(f))
	}
	return page
}

func pageFinding(f review.Finding) architecture.Finding {
	message, advice := f.Explained()
	subject := f.Subject
	if subject == f.File || strings.HasPrefix(message, subject+" ") {
		subject = ""
	}
	return architecture.Finding{Severity: string(f.Severity), File: f.File, Line: f.Line, Subject: subject, Message: message, Advice: advice}
}
