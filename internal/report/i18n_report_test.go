package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/i18n"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

func TestSummaryRendersInChinese(t *testing.T) {
	generator := &SummaryReportGenerator{Translator: i18n.New("zh-CN")}
	files := []*pb.File{fileWithRisk("a.go", 0.9, 50, 4)}
	out := generator.Render(files, aggregatedForTest())

	for _, want := range []string{"可维护性", "中等", "重点治理区域", "可维护性指数 50", "4 次提交", "耦合度", "规模"} {
		if !strings.Contains(out, want) {
			t.Errorf("Chinese summary misses %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Maintainability index") {
		t.Errorf("Chinese summary still contains English labels:\n%s", out)
	}
}

func TestMarkdownRendersInChinese(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.md")
	pa := aggregatedForTest()
	pa.ByProgrammingLanguage = map[string]analyzer.Aggregated{"Golang": pa.Combined}
	generator := NewMarkdownReportGeneratorForLanguage(path, "zh-CN")
	reports, err := generator.Generate([]*pb.File{}, pa)
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || !strings.Contains(reports[0].Description, "Markdown 报告") {
		t.Errorf("unexpected generated report description: %+v", reports)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"AST Metrics 报告", "## 概览", "可维护性指数：", "| 语言 | 代码行数 | 可维护性指数 |", "重构候选", "人员单点风险", "感谢使用 AST Metrics！"} {
		if !strings.Contains(text, want) {
			t.Errorf("Chinese markdown misses %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"AST Metrics report", "Maintainability index:", "Candidates for refactoring", "Thank you for using"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("Chinese markdown still contains %q", unwanted)
		}
	}
}

func TestHtmlRendersInChinese(t *testing.T) {
	dir := t.TempDir()
	files := []*pb.File{{Path: "/project/src/a.go", ProgrammingLanguage: "Golang", Stmts: &pb.Stmts{}}}
	pa := analyzer.NewAggregator(files, nil).Aggregates()
	generator := NewHtmlReportGeneratorForLanguage(dir, "zh-CN")
	reports, err := generator.Generate(files, pa)
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || !strings.Contains(reports[0].Description, "HTML 报告") {
		t.Errorf("unexpected generated report description: %+v", reports)
	}
	page, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	for _, want := range []string{`<html lang="zh-CN">`, "概览", "代码构成", "可维护性", "全部语言", `window.__AST_I18N__`} {
		if !strings.Contains(html, want) {
			t.Errorf("Chinese index page misses %q", want)
		}
	}
	if strings.Contains(html, `"report.html.msg.`) {
		t.Errorf("Chinese index page leaked a raw message key")
	}
	if strings.Contains(html, `lang="en"`) {
		t.Errorf("Chinese index page kept lang=en")
	}
}
