package report

import (
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

type ReportersFactory struct {
	Configuration *configuration.Configuration
}

func (v *ReportersFactory) Factory(configuration *configuration.Configuration) []Reporter {
	reporters := []Reporter{}
	lang := ""
	if v.Configuration != nil {
		lang = v.Configuration.Language
	}
	if configuration != nil && configuration.Language != "" {
		lang = configuration.Language
	}
	tr := i18n.New(lang)
	if v.Configuration.Reports.HasReports() {
		if v.Configuration.Reports.Html != "" {
			reporters = append(reporters, NewHtmlReportGeneratorForLanguage(v.Configuration.Reports.Html, tr.Language()))
		}
		if v.Configuration.Reports.Markdown != "" {
			reporters = append(reporters, NewMarkdownReportGeneratorForLanguage(v.Configuration.Reports.Markdown, tr.Language()))
		}
		if v.Configuration.Reports.Json != "" {
			reporters = append(reporters, NewJsonReportGeneratorForLanguage(v.Configuration.Reports.Json, v.Configuration.Reports.JsonFunctions, tr.Language()))
		}
		if v.Configuration.Reports.OpenMetrics != "" {
			reporters = append(reporters, NewOpenMetricsReportGeneratorForLanguage(v.Configuration.Reports.OpenMetrics, tr.Language()))
		}
		if v.Configuration.Reports.Sarif != "" {
			reporters = append(reporters, NewSarifReportGeneratorForLanguage(v.Configuration.Reports.Sarif, v.Configuration.Reports.SarifMaxLevel, tr.Language()))
		}
	}

	return reporters
}
