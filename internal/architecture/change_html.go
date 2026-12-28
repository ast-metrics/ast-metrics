package architecture

import (
	_ "embed"
	"html/template"
	"io"
	"path"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/report/templates"
)

//go:embed change_report.html
var changePage string

//go:embed change_download.js
var downloadScript string

//go:embed cochange.html
var historyPage string

//go:embed cochange.js
var historyScript string

//go:embed complexity.html
var scorePage string

//go:embed complexity.js
var scoreScript string

//go:embed change_findings.html
var findingsPage string

//go:embed change_findings.js
var findingsScript string

//go:embed change_links.js
var linkScript string

//go:embed change_share.js
var shareScript string

var changeTemplate = template.Must(template.New("change").Funcs(template.FuncMap{
	"dirLabel":  func(s string) string { return strings.TrimSuffix(s, path.Base(s)) },
	"baseLabel": path.Base, "logo": templates.LogoURL, "count": count, "fileLabel": fileLabel, "fileY": func(i int) int { return 120 + 45*i },
}).Parse(changePage + historyPage + scorePage + findingsPage))

// WriteHTML keeps the human-readable comparison available without JavaScript.
// Filtering and copying the PR summary are progressive enhancements.
func (c *Change) WriteHTML(w io.Writer) error {
	data := struct {
		*Change
		ShortSHA, Headline                                         string
		Download, HistoryJS, ScoreJS, LinksJS, ShareJS, FindingsJS template.JS
		Items                                                      []changePanel
	}{Change: c, Download: template.JS(downloadScript), HistoryJS: template.JS(historyScript), ScoreJS: template.JS(scoreScript), LinksJS: template.JS(linkScript), ShareJS: template.JS(shareScript), FindingsJS: template.JS(findingsScript), Headline: c.headline(), ShortSHA: c.Sha[:min(7, len(c.Sha))]}
	for _, fact := range c.Facts {
		data.Items = append(data.Items, panelFor(fact))
	}
	return changeTemplate.Execute(w, data)
}
