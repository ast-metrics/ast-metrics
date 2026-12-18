package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
)

func TestOverviewPriorities(t *testing.T) {
	files := []*pb.File{
		{Path: "/src/x.go", ProgrammingLanguage: "Golang", Stmts: &pb.Stmts{}},
		{Path: "/src/x_test.go", ProgrammingLanguage: "Golang", Stmts: &pb.Stmts{}, IsTest: true},
	}
	project := analyzer.NewAggregator(files, nil).Aggregates()
	cm := twoCommunities()
	cm.Actions = []analyzer.CommunityAction{{Title: "Cut A → B", Gain: "Break a cycle", Communities: []string{"0", "1"}}}
	project.Combined.Community = cm
	project.Combined.TestQuality = &analyzer.TestQualityMetrics{
		NbTestFiles: 1, NbProdClasses: 2, NbTestedClasses: 1,
		GodTests:      []analyzer.TestFileMetrics{{FilePath: files[1].Path, SUTFanOut: 6}},
		OrphanClasses: []analyzer.OrphanClass{{ClassName: "<unsafe>", FilePath: files[0].Path, Complexity: 20}},
	}
	d := t.TempDir()
	_, err := NewHtmlReportGenerator(d).Generate(files, project)
	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(d, "index.html"))
	require.NoError(t, err)
	page := string(content)
	require.Contains(t, page, "communities.html#community-0")
	require.Contains(t, page, "Check tests for &lt;unsafe&gt;")
	require.Contains(t, page, "Review x_test.go")
	require.Less(t, strings.Index(page, "Where to start"), strings.Index(page, "x-ref=\"rows\""))
	items := overviewPriorities(scopeDef{Suffix: "_Golang", View: project.Combined})
	require.Len(t, items, 3)
	require.Equal(t, "communities_Golang.html#community-0", items[0].URL)
	for i, f := range files {
		key := hashPathForExplorer(f.Path)
		require.Contains(t, page, "explorer.html?file="+key)
		require.Equal(t, "explorer_Golang.html?file="+key, items[2-i].URL)
	}
	project.Combined.Community = nil
	project.Combined.TestQuality.NbTestedClasses = 0
	require.Empty(t, overviewPriorities(scopeDef{View: project.Combined}))
	require.Empty(t, overviewPriorities(scopeDef{}))
}
