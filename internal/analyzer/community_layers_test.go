package analyzer

import (
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
)

func TestCommunityChurnLayerRanksTheCommunities(t *testing.T) {
	cm := &CommunityMetrics{Communities: []*Community{
		{ID: "0", HistoryCommits: 40}, {ID: "1", HistoryCommits: 3}, {ID: "2"}, {ID: SharedID, HistoryCommits: 3},
	}}
	churn := CommunityChurnLayer(cm)
	assert.Equal(t, LayerCommunity, churn.Unit)
	assert.True(t, churn.Ranked)
	assert.Equal(t, 1.0, churn.Values["0"])
	assert.InDelta(t, 1.5/3, churn.Values["1"], 1e-9)
	assert.Equal(t, 0.0, churn.Values["2"])
	assert.Equal(t, 0, len(CommunityChurnLayer(nil).Values))
}

func TestCommunityHotspotLayerIsAShareOfTheFiles(t *testing.T) {
	file := func(path string, risk float64, test bool) *pb.File {
		return &pb.File{Path: path, IsTest: test, Stmts: &pb.Stmts{Analyze: &pb.Analyze{Risk: &pb.Risk{Score: risk}}}}
	}
	cm := &CommunityMetrics{FileCommunities: map[string][]string{
		"a.php": {"0"}, "b.php": {"0"}, "c.php": {"0", "1"}, "d.php": {"1"}, "t.php": {"1"},
	}}
	files := []*pb.File{
		file("a.php", 0.9, false), file("b.php", 0.1, false), file("c.php", RiskHotspot, false),
		file("d.php", 0.2, false), file("t.php", 1, true), file("loose.php", 1, false),
	}
	hot := CommunityHotspotLayer(cm, files)
	assert.Equal(t, LayerCommunity, hot.Unit)
	assert.Equal(t, "risk (share >= 0.7)", hot.Name)
	assert.InDelta(t, 2.0/3, hot.Values["0"], 1e-9)
	// the test file and the file in no community take no part
	assert.InDelta(t, 1.0/2, hot.Values["1"], 1e-9)
	assert.Len(t, hot.Values, 2)
	assert.Len(t, CommunityHotspotLayer(nil, files).Values, 0)
}
