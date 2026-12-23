package review

import (
	"fmt"
	"strings"
)

// metricDelta is the net change of a metric family across every finding,
// e.g. every complexity regression and improvement summed together.
type metricDelta struct {
	label          string
	delta          float64
	decimals       int
	higherIsBetter bool
}

// metricFamilies lists every checklist line, in display order: the internal
// key used to sum matching findings, the label shown to the reader, how many
// decimals its delta needs (Bugs is a small fractional estimate, everything
// else is effectively an integer count), and whether a rising value is good
// news (Maintainability) or bad news (everything else).
//
// The delta itself is always the natural After - Before change, so the
// number reads the same way an English sentence would ("Complexity: +7"
// means complexity went up by 7); the icon alone judges whether that
// direction is good or bad, so numbers never have to lie about their sign
// to fit a single "positive is always better" convention.
var metricFamilies = []struct {
	key            string
	label          string
	decimals       int
	higherIsBetter bool
}{
	{"Complexity", "Complexity", 0, false},
	{"Maintainability", "Ease of maintenance", 0, true},
	{"Coupling", "Outgoing dependencies", 0, false},
	{"Bugs", "Halstead defect estimate", 2, false},
}

// metricDeltas lists only families with findings, in a stable order.
func (r *Result) metricDeltas() []metricDelta {
	sums := map[string]float64{}
	add := func(f Finding) {
		switch {
		case f.Rule == "new-complex-function" || strings.HasPrefix(f.Rule, "complexity-"):
			sums["Complexity"] += f.After - f.Before
		case strings.HasPrefix(f.Rule, "maintainability-"):
			sums["Maintainability"] += f.After - f.Before
		case f.Rule == "coupling-regression":
			sums["Coupling"] += f.After - f.Before
		case strings.HasPrefix(f.Rule, "bugs-"):
			sums["Bugs"] += f.After - f.Before
		}
	}
	for _, f := range r.Regressions {
		add(f)
	}
	for _, f := range r.Improvements {
		add(f)
	}

	deltas := make([]metricDelta, 0, len(metricFamilies))
	for _, family := range metricFamilies {
		if _, found := sums[family.key]; !found {
			continue
		}
		deltas = append(deltas, metricDelta{
			label:          family.label,
			delta:          sums[family.key],
			decimals:       family.decimals,
			higherIsBetter: family.higherIsBetter,
		})
	}
	return deltas
}

// icon is a per-line status marker, so the good/bad signal sits next to each
// metric instead of being collapsed into a single icon on the headline. The
// trailing space is part of the icon itself: "⚠️" renders narrower than "✅"
// and "➖" in most fonts, so it needs an extra space to stay aligned with
// the others.
func (d metricDelta) icon() string {
	if d.delta == 0 {
		return "➖ "
	}
	improved := d.delta < 0
	if d.higherIsBetter {
		improved = d.delta > 0
	}
	if improved {
		return "✅ "
	}
	return "⚠️  "
}

// describe renders the signed, natural delta. The icon already carries the
// good/bad signal, so the number can stay compact and honest about what
// actually changed.
func (d metricDelta) describe() string {
	if d.delta == 0 {
		return fmt.Sprintf("%s: -", d.label)
	}
	return fmt.Sprintf("%s: %+.*f", d.label, d.decimals, d.delta)
}
