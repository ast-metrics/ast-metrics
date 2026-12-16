package analyzer

import (
	"fmt"
	"math"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetRiskIsOneAtTheCornerAndZeroAtTheOrigin(t *testing.T) {
	ra := NewRiskAnalyzer()
	assert.InDelta(t, 1, ra.GetRisk(1, 1), 1e-9)
	assert.Equal(t, 0.0, ra.GetRisk(0, 0))
	// one axis at its top, the other at its bottom: distance 1, risk 0
	assert.Equal(t, 0.0, ra.GetRisk(1, 0))
	assert.InDelta(t, 1-math.Sqrt(0.5), ra.GetRisk(0.5, 0.5), 1e-9)
	// ranks out of range are clamped
	assert.InDelta(t, 1, ra.GetRisk(2, 3), 1e-9)
}

func TestRankOfSharesTiesAndKeepsZeroAtZero(t *testing.T) {
	// the zeros are not ranked: 1 holds the first of four ranks, and the two
	// 2 share the middle of the second and the third
	rank := rankOf([]float64{0, 0, 0, 2, 1, 100, 2})
	assert.Equal(t, 0.0, rank(0))
	assert.InDelta(t, 1.0/4, rank(1), 1e-9)
	assert.InDelta(t, 2.5/4, rank(2), 1e-9)
	assert.Equal(t, 1.0, rank(100))
	// a value between two others ranks above the lower one, below the upper
	assert.InDelta(t, 3.5/4, rank(50), 1e-9)

	assert.Equal(t, 0.0, rankOf(nil)(3))
	// one commit for every file is the ordinary, not the top
	assert.InDelta(t, 2.0/3, rankOf([]float64{5, 5, 5})(5), 1e-9)
}

// riskFile builds a file changed commits times, holding classes of the given
// maintainability indexes, or, without any, of the given cyclomatic
// complexity.
func riskFile(path string, commits int, cyclomatic int32, maintainability ...float64) *pb.File {
	file := &pb.File{
		Path:    path,
		Commits: &pb.Commits{},
		Stmts: &pb.Stmts{Analyze: &pb.Analyze{
			Complexity: &pb.Complexity{Cyclomatic: &cyclomatic},
		}},
	}
	for i := 0; i < commits; i++ {
		file.Commits.Commits = append(file.Commits.Commits, &pb.Commit{Hash: fmt.Sprintf("%s-%d", path, i)})
	}
	for i, mi := range maintainability {
		file.Stmts.StmtClass = append(file.Stmts.StmtClass, &pb.StmtClass{
			Name:  &pb.Name{Short: fmt.Sprintf("C%d", i), Qualified: fmt.Sprintf("%s\\C%d", path, i)},
			Stmts: &pb.Stmts{Analyze: &pb.Analyze{Maintainability: &pb.Maintainability{MaintainabilityIndex: &mi}}},
		})
	}
	return file
}

func analyzeRisk(files ...*pb.File) {
	NewRiskAnalyzer().Analyze(ProjectAggregated{Combined: Aggregated{ConcernedFiles: files}})
}

func scoreOf(file *pb.File) float64 { return file.Stmts.Analyze.Risk.Score }

func TestRiskOfAFileWithManyClassesIsItsWorstClass(t *testing.T) {
	many := riskFile("many.php", 10, 200, 20, 20, 20, 20, 20, 20, 20, 20, 20, 20)
	one := riskFile("one.php", 10, 200, 20)
	others := []*pb.File{many, one}
	for i := 0; i < 8; i++ {
		others = append(others, riskFile(fmt.Sprintf("o%d.php", i), i, 5, 90))
	}
	analyzeRisk(others...)

	assert.LessOrEqual(t, scoreOf(many), 1.0)
	assert.Greater(t, scoreOf(many), 0.0)
	// ten copies of one class weigh what one does: the score is a maximum,
	// not a sum, and the cyclomatic complexity of the file is not added on top
	assert.InDelta(t, scoreOf(one), scoreOf(many), 1e-9)
	for _, class := range many.Stmts.StmtClass {
		assert.InDelta(t, scoreOf(many), class.Stmts.Analyze.Risk.Score, 1e-9)
	}
}

func TestEveryRiskStaysInTheUnitInterval(t *testing.T) {
	files := []*pb.File{}
	for i := 0; i < 30; i++ {
		mis := []float64{}
		for j := 0; j < i%7; j++ {
			mis = append(mis, float64(10+j*3))
		}
		files = append(files, riskFile(fmt.Sprintf("f%d", i), i*i%17, int32(i*13%41), mis...))
	}
	analyzeRisk(files...)
	analyzeRisk(files...) // the score is assigned, never accumulated
	for _, f := range files {
		assert.GreaterOrEqual(t, scoreOf(f), 0.0, f.Path)
		assert.LessOrEqual(t, scoreOf(f), 1.0, f.Path)
	}
}

func TestAnOutlierDoesNotFlattenTheChurn(t *testing.T) {
	// One file changed a thousand times. Normalised by the maximum, every
	// other file would sit near no churn at all and score 0.
	files := []*pb.File{riskFile("outlier.go", 1000, 1)}
	for i := 1; i <= 9; i++ {
		files = append(files, riskFile(fmt.Sprintf("f%d.go", i), i, int32(i*10)))
	}
	analyzeRisk(files...)

	busiest := files[9] // 9 commits, the most complex file
	assert.Greater(t, scoreOf(busiest), RiskHotspot)
	// and the outlier, the simplest file, is no hotspot
	assert.Less(t, scoreOf(files[0]), RiskHotspot)
}

func TestProceduralFilesKeepTheirOrdering(t *testing.T) {
	// Both ranks grow with the index: the order is the one the maximum gave.
	files := []*pb.File{}
	for i := 1; i <= 6; i++ {
		files = append(files, riskFile(fmt.Sprintf("p%d.go", i), i*2, int32(i*5)))
	}
	analyzeRisk(files...)
	for i := 1; i < len(files); i++ {
		assert.Greater(t, scoreOf(files[i]), scoreOf(files[i-1]), files[i].Path)
	}
	assert.InDelta(t, 1, scoreOf(files[5]), 1e-9)
}

func TestTestsTakeNoRankFromTheCode(t *testing.T) {
	code := []*pb.File{riskFile("a.go", 1, 5), riskFile("b.go", 2, 10)}
	analyzeRisk(code...)
	before := scoreOf(code[1])

	test := riskFile("b_test.go", 50, 500)
	test.IsTest = true
	analyzeRisk(append(code, test)...)
	assert.InDelta(t, before, scoreOf(code[1]), 1e-9)
	assert.InDelta(t, 1, scoreOf(test), 1e-9)
}

func TestNoHistoryMeansNoRisk(t *testing.T) {
	files := []*pb.File{riskFile("a.php", 0, 50, 10), riskFile("b.go", 0, 80)}
	files[0].Commits = nil
	analyzeRisk(files...)
	for _, f := range files {
		require.NotNil(t, f.Stmts.Analyze.Risk)
		assert.Equal(t, 0.0, scoreOf(f), f.Path)
	}
}
