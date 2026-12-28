package report

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
)

func TestGenerate(t *testing.T) {
	tests := []struct {
		name        string
		reportPath  string
		expectError bool
	}{
		{
			name:        "Test with valid report path",
			reportPath:  "", // will be set to a temp file path in test body
			expectError: false,
		},
		{
			name:        "Test with empty report path",
			reportPath:  "",
			expectError: false,
		},
		{
			name:        "Test with non-writable report path",
			reportPath:  filepath.Join(t.TempDir(), "blocker", "report.md"),
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Use a temp directory for portable paths
			reportPath := tt.reportPath
			if tt.name == "Test with valid report path" {
				reportPath = filepath.Join(t.TempDir(), "build", "reports", "report.md")
			} else if tt.expectError {
				if err := os.WriteFile(filepath.Dir(reportPath), nil, 0644); err != nil {
					t.Fatal(err)
				}
			}
			generator := &MarkdownReportGenerator{ReportPath: reportPath}
			files := []*pb.File{}
			projectAggregated := analyzer.ProjectAggregated{}

			_, err := generator.Generate(files, projectAggregated)

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected an error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("Did not expect an error but got: %v", err)
				} else {
					if reportPath != "" {
						if _, err := os.Stat(reportPath); os.IsNotExist(err) {
							t.Errorf("Report file was not created")
						} else {
							// cleanup
							os.Remove(reportPath)
						}
					}
				}
			}
		})
	}
}

func TestGenerateWithTemplateFiles(t *testing.T) {
	// Create a temporary directory for templates and output
	tmpDir, err := ioutil.TempDir("", "md-report")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	templatesDir := filepath.Join(tmpDir, "templates")
	_ = os.MkdirAll(templatesDir, 0o755)
	generator := &MarkdownReportGenerator{ReportPath: filepath.Join(tmpDir, "report.md")}
	files := []*pb.File{}
	projectAggregated := analyzer.ProjectAggregated{}

	// Create a temporary template file
	_ = ioutil.WriteFile(filepath.Join(templatesDir, "index.md"), []byte("Test template"), 0o644)

	reports, err := generator.Generate(files, projectAggregated)

	if err != nil {
		t.Errorf("Did not expect an error but got: %v", err)
	} else {
		if _, err := os.Stat(generator.ReportPath); os.IsNotExist(err) {
			t.Errorf("Report file was not created")
		} else {
			// cleanup
			os.Remove(generator.ReportPath)
		}
	}

	assert.Equal(t, 1, len(reports))
}

func TestMarkdownListsTheRiskiestFiles(t *testing.T) {
	index := 71.4
	scored := func(path string, risk float64, test bool) *pb.File {
		return &pb.File{Path: path, IsTest: test, Commits: &pb.Commits{Count: 3}, Stmts: &pb.Stmts{
			StmtClass: []*pb.StmtClass{{Name: &pb.Name{Qualified: "Class"}, Stmts: &pb.Stmts{Analyze: &pb.Analyze{}}}},
			Analyze:   &pb.Analyze{Risk: &pb.Risk{Score: risk}, Maintainability: &pb.Maintainability{MaintainabilityIndex: &index}},
		}}
	}
	path := filepath.Join(t.TempDir(), "report.md")
	project := analyzer.ProjectAggregated{}
	project.Combined.ConcernedFiles = []*pb.File{scored("calm.go", 0, false), scored("low.go", 0.5, false), scored("context.go", 1.99, false), scored("context_test.go", 5, true)}
	_, err := (&MarkdownReportGenerator{ReportPath: path}).Generate(nil, project)
	assert.NoError(t, err)
	content, err := os.ReadFile(path)
	assert.NoError(t, err)
	// a checkout on Windows may give the template its line endings
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	assert.Contains(t, text, "| --- | --- | --- | --- |\n| context.go | 1.99 | 71 | 3 |\n| low.go | 0.50 | 71 | 3 |\n")
	assert.NotContains(t, string(content), "calm.go")
	assert.NotContains(t, string(content), "context_test.go")
}

func TestMarkdownGivesEachLanguageItsOwnRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.md")
	project := analyzer.ProjectAggregated{ByProgrammingLanguage: map[string]analyzer.Aggregated{
		"Golang": {CommitCountForPeriod: 7, BusFactor: 1, TopCommitters: []analyzer.TopCommitter{{Name: "Ada", Count: 5}, {Name: "Bob", Count: 2}}},
		"PHP":    {CommitCountForPeriod: 4},
	}}
	_, err := (&MarkdownReportGenerator{ReportPath: path}).Generate(nil, project)
	assert.NoError(t, err)
	content, err := os.ReadFile(path)
	assert.NoError(t, err)
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	assert.NotContains(t, text, "||")
	assert.Contains(t, text, "| --- | --- | --- | --- | --- |\n| **Golang** | 0 | 🔴 0 | 0.00 | 0 |\n| **PHP** | 0 | 🔴 0 | 0.00 | 0 |\n\n")
	assert.Contains(t, text, "| --- | --- | --- | --- |\n| **Golang** | 7 | 1 | Ada (5), Bob (2) |\n| **PHP** | 4 | 0 |  |\n\n")
	assert.Contains(t, text, "| --- | --- | --- | --- |\n| No component with high risk found |\n\n")
}
