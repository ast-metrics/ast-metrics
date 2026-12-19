package report

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
)

func TestComparePageShowsWholePathsAndOneIndexPerFile(t *testing.T) {
	index := 40.2
	class := func(mi float64) *pb.StmtClass {
		return &pb.StmtClass{Stmts: &pb.Stmts{Analyze: &pb.Analyze{Maintainability: &pb.Maintainability{MaintainabilityIndex: &mi}}}}
	}
	file := func(path string, m *pb.Maintainability) *pb.File {
		return &pb.File{Path: path, ShortPath: path, LinesOfCode: &pb.LinesOfCode{}, Stmts: &pb.Stmts{
			StmtClass: []*pb.StmtClass{class(0), class(71)},
			Analyze:   &pb.Analyze{Maintainability: m, Complexity: &pb.Complexity{}, Coupling: &pb.Coupling{}},
		}}
	}
	project := analyzer.ProjectAggregated{}
	project.Combined.Comparaison = &analyzer.Comparaison{ChangedFiles: []analyzer.ChangedFile{
		{Status: analyzer.ADDED, LatestVersion: file("cmd/main.go", &pb.Maintainability{MaintainabilityIndex: &index})},
		{Status: analyzer.ADDED, LatestVersion: file("data/empty.go", nil)},
	}}
	dir := t.TempDir()
	_, err := (&HtmlReportGenerator{ReportPath: dir}).Generate(nil, project)
	require.NoError(t, err)
	page, err := os.ReadFile(filepath.Join(dir, "compare.html"))
	require.NoError(t, err)

	// Without its semicolon, the mark swallows a first letter from a to f.
	rows := regexp.MustCompile(`(?s)&#x200E;(\S+)\s*</acronym>.*?<span[^>]*>\s*(.*?)\s*</span>`).FindAllSubmatch(page, -1)
	require.Len(t, rows, 2)
	require.Equal(t, "cmd/main.go 40", string(rows[0][1])+" "+string(rows[0][2]))
	require.Equal(t, "data/empty.go -", string(rows[1][1])+" "+string(rows[1][2]))
}
