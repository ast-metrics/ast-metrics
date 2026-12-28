package architecture

import (
	"cmp"
	"slices"
)

// With no base, impact lists declarations without assigning a change.
func (d declaration) classify(base string, key string, before declarations) (Export, bool) {
	if base == "" {
		return d.Export, true
	}
	old, exists := before[key]
	switch {
	case !exists:
		d.Change = "added"
	case old.signature == d.signature:
		return Export{}, false
	default:
		d.Change = "changed"
	}
	return d.Export, true
}

func (lang exportLanguage) compare(base string, before, after declarations, skipped map[string]bool) []Export {
	var exports []Export
	for key, d := range after {
		if skipped[lang.scope(d.File)] {
			continue
		}
		if item, include := d.classify(base, key, before); include {
			exports = append(exports, item)
		}
	}
	for key, d := range before {
		if _, ok := after[key]; !ok && !skipped[lang.scope(d.File)] {
			d.Change = "removed"
			exports = append(exports, d.Export)
		}
	}
	slices.SortFunc(exports, func(a, b Export) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
	})
	return exports
}
