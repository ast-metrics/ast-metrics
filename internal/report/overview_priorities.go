package report

import (
	"fmt"
	"net/url"
	"path/filepath"
)

type overviewPriority struct {
	Category, Title, Reason, URL string
}

// Use the rankings already computed for this scope. Keep one entry per
// subject so three similar findings cannot crowd out everything else.
func overviewPriorities(scope scopeDef) []overviewPriority {
	var items []overviewPriority
	view := scope.View
	if cm := view.Community; cm != nil {
		for _, action := range cm.Actions {
			if len(action.Communities) == 0 {
				continue
			}
			reason := action.Gain
			if reason == "" {
				reason = action.Detail
			}
			items = append(items, overviewPriority{
				Category: "Communities", Title: action.Title, Reason: reason,
				URL: "communities" + scope.Suffix + ".html#community-" + url.PathEscape(action.Communities[0]),
			})
			break
		}
	}
	q := view.TestQuality
	if q == nil || q.NbTestFiles == 0 || q.NbTestedClasses == 0 {
		return items
	}
	explorer := func(path string) string {
		return "explorer" + scope.Suffix + ".html?file=" + hashPathForExplorer(path)
	}
	if len(q.GodTests) > 0 {
		test := q.GodTests[0]
		items = append(items, overviewPriority{
			Category: "Test isolation", Title: "Review " + filepath.Base(test.FilePath),
			Reason: fmt.Sprintf("This test file references %d structures.", test.SUTFanOut),
			URL:    explorer(test.FilePath),
		})
	}
	// The analyzer orders unmatched structures by complexity and coupling.
	// Only suggest checking a test link when the code is complex in itself.
	for _, orphan := range q.OrphanClasses {
		if orphan.Complexity < 10 {
			continue
		}
		items = append(items, overviewPriority{
			Category: "Test traceability", Title: "Check tests for " + orphan.ClassName,
			Reason: fmt.Sprintf("Complexity %d. No static link to a test was found.", orphan.Complexity),
			URL:    explorer(orphan.FilePath),
		})
		break
	}
	return items
}
