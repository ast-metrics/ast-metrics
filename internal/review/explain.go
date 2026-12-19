package review

import "fmt"

// Decision is one branch of a function and what it adds to its cognitive
// complexity.
type Decision struct {
	Line, Points int
	Kind         string
}

// AboutComplexity tells whether a function got too many branches, the findings
// Explain has something to add to.
func (f Finding) AboutComplexity() bool {
	return f.Rule == "new-complex-function" || f.Rule == "complexity-regression"
}

// Explain points each complexity regression at the costliest branch among the
// lines the change wrote. decisions gives the branches of a function, nil when
// they are unknown.
func (r *Result) Explain(written Lines, decisions func(file, function string, line int) []Decision) {
	for i := range r.Regressions {
		f := &r.Regressions[i]
		if !f.AboutComplexity() {
			continue
		}
		var best Decision
		for _, d := range decisions(f.File, f.Subject, f.Line) {
			if d.Points > best.Points && written.touches(f.File, d.Line, d.Line) {
				best = d
			}
		}
		// A lone point is an else or an operator: no place to start.
		if best.Points < 2 {
			continue
		}
		f.DecisionLine = best.Line
		f.Suggestion = fmt.Sprintf("Look at line %d first (%s): the costliest branch you wrote here, %d cognitive points.", best.Line, best.Kind, best.Points)
	}
}
