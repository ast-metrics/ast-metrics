// Package templates exposes shared assets for standalone reports.
package templates

import (
	_ "embed"
	"encoding/base64"
	"html/template"
)

//go:embed html/images/logo-ast-metrics-small.png
var logo []byte

// LogoURL embeds the report's original image for offline use.
func LogoURL() template.URL {
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(logo))
}
