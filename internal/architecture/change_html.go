package architecture

import (
	_ "embed"
	"html/template"
	"io"
)

//go:embed change_report.html
var changePage string

var changeTemplate = template.Must(template.New("change").Funcs(template.FuncMap{"count": count}).Parse(changePage))

// WriteHTML keeps the human-readable comparison available without JavaScript.
// Filtering and copying the PR summary are progressive enhancements.
func (c *Change) WriteHTML(w io.Writer) error {
	data := struct {
		*Change
		ShortSHA, Headline string
		Items              []changeItem
	}{Change: c, Headline: c.headline(), ShortSHA: c.Sha[:min(8, len(c.Sha))]}
	for _, fact := range c.Facts {
		data.Items = append(data.Items, describeChange(fact))
	}
	return changeTemplate.Execute(w, data)
}
