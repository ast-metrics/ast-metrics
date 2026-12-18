package architecture

import (
	_ "embed"
	"html/template"
	"io"

	"github.com/ast-metrics/ast-metrics/internal/report/templates"
)

//go:embed change_report.html
var changePage string

//go:embed change_download.js
var downloadScript string

var changeTemplate = template.Must(template.New("change").Funcs(template.FuncMap{"logo": templates.LogoURL, "count": count, "fileLabel": fileLabel, "fileY": func(i int) int { return 120 + 45*i }}).Parse(changePage))

// WriteHTML keeps the human-readable comparison available without JavaScript.
// Filtering and copying the PR summary are progressive enhancements.
func (c *Change) WriteHTML(w io.Writer) error {
	data := struct {
		*Change
		ShortSHA, Headline string
		Download           template.JS
		Items              []changePanel
	}{Change: c, Download: template.JS(downloadScript), Headline: c.headline(), ShortSHA: c.Sha[:min(8, len(c.Sha))]}
	for _, fact := range c.Facts {
		data.Items = append(data.Items, panelFor(fact))
	}
	return changeTemplate.Execute(w, data)
}
