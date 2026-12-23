package review

import (
	"fmt"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
)

// maxUnprecedentedFindings bounds the pairs of communities told as touched
// together for the first time: past three, the change is a sweep and the
// list of communities says it better than one finding per pair.
const maxUnprecedentedFindings = 3

// FootprintFindings turns what a change does to the communities into
// findings: the dependencies it adds between communities that had none, and
// the communities it touches together where no commit of the year did.
func FootprintFindings(footprint *analyzer.CommunityFootprint) []Finding {
	if footprint == nil {
		return nil
	}
	findings := []Finding{}
	for _, crossing := range footprint.Crossings {
		carriers := make([]string, 0, len(crossing.Carriers))
		for _, link := range crossing.Carriers {
			carriers = append(carriers, link.From+" uses "+link.To)
		}
		if more := crossing.CarrierCount - len(crossing.Carriers); more > 0 {
			carriers = append(carriers, fmt.Sprintf("%d more", more))
		}
		message := fmt.Sprintf("%s now depends on %s, which it did not use before: %s.", crossing.From, crossing.To, strings.Join(carriers, ", "))
		if crossing.Mutual {
			message += fmt.Sprintf(" %s already depended on %s: the two now depend on each other.", crossing.To, crossing.From)
		}
		findings = append(findings, Finding{
			Kind: KindRegression, Severity: SeverityLow, Rule: "community.crossing",
			File: crossing.File, Line: crossing.Line, Subject: crossing.From + " → " + crossing.To,
			Message:    message,
			Suggestion: fmt.Sprintf("If %s is meant to rely on %s, nothing to do; otherwise pass what it needs through what it already uses.", crossing.From, crossing.To),
			After:      float64(crossing.Weight),
		})
	}
	files := map[string]string{}
	for _, touched := range footprint.Touched {
		if len(touched.Files) > 0 {
			files[touched.ID] = touched.Files[0]
		}
	}
	told := 0
	for _, pair := range footprint.Together {
		if pair.Verdict != analyzer.PairUnprecedented || told == maxUnprecedentedFindings {
			continue
		}
		told++
		findings = append(findings, Finding{
			Kind: KindRegression, Severity: SeverityLow, Rule: "community.unprecedented",
			File: files[pair.AID], Subject: pair.A + " + " + pair.B,
			Message: fmt.Sprintf("The change touches %s and %s together, which no commit did this year (%d and %d commits touched each).",
				pair.A, pair.B, pair.CommitsA, pair.CommitsB),
			Suggestion: "Either the change couples two parts of the code that were apart, or the same edit has to be made in both: check whether one of them should own it.",
		})
	}
	return findings
}

// footprintLines says in a few lines which communities the change touched,
// and what the history says of those it touched together.
func (r *Result) footprintLines() []string {
	f := r.Footprint
	if f == nil || len(f.Touched) == 0 {
		return nil
	}
	one, many := "class", "classes"
	if f.Granularity == analyzer.GranularityNamespace {
		one, many = "package", "packages"
	}
	parts := make([]string, 0, len(f.Touched))
	for i, t := range f.Touched {
		if i == 6 {
			parts = append(parts, fmt.Sprintf("%d more", len(f.Touched)-i))
			break
		}
		name := t.Name
		if t.Shared {
			name = "the shared kernel"
		}
		if i == 0 {
			unit := many
			if t.UnitCount == 1 {
				unit = one
			}
			parts = append(parts, fmt.Sprintf("%s (%d %s)", name, t.UnitCount, unit))
		} else {
			parts = append(parts, fmt.Sprintf("%s (%d)", name, t.UnitCount))
		}
	}
	lines := []string{"Communities touched: " + strings.Join(parts, ", ") + "."}
	if f.Familiar == 1 && f.Pairs == 1 {
		lines = append(lines, "These two communities also changed together earlier this year.")
	} else if f.Familiar > 0 {
		lines = append(lines, fmt.Sprintf("%d of %d pairs of these communities also changed together earlier this year.", f.Familiar, f.Pairs))
	}
	return lines
}
