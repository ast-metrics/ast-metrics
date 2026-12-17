package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func layerByKey(layers []mapLayer, key string) *mapLayer {
	for i := range layers {
		if layers[i].Key == key {
			return &layers[i]
		}
	}
	return nil
}

func TestTheMapHasNoLayerWithoutHistory(t *testing.T) {
	cm := &analyzer.CommunityMetrics{Communities: []*analyzer.Community{{ID: "0", BusFactor: 1}}}
	assert.Empty(t, communityMapLayers(cm, nil))
	assert.Empty(t, communityMapLayers(nil, nil))
	assert.Equal(t, "[]", communityMapLayersJSON(nil, nil))
}

func TestTheMapLayersTintTheCommunitiesTheySaySomethingAbout(t *testing.T) {
	cm := &analyzer.CommunityMetrics{
		HistoryAvailable: true, HistoryCommits: 60,
		Communities: []*analyzer.Community{
			{ID: "0", HistoryCommits: 40, BusFactor: 1, OwnerGroups: []analyzer.OwnerGroup{{People: 2, Commits: 20, Files: 4}, {People: 1, Commits: 10, Files: 3}}},
			{ID: "1", HistoryCommits: 12, BusFactor: 2},
			{ID: "2", HistoryCommits: 3, BusFactor: 1},
			{ID: "3", BusFactor: 5, HistoryCommits: 30},
		},
		FileCommunities: map[string][]string{"a.php": {"0"}, "b.php": {"1"}},
	}
	files := []*pb.File{
		{Path: "a.php", Stmts: &pb.Stmts{Analyze: &pb.Analyze{Risk: &pb.Risk{Score: 0.9}}}},
		{Path: "b.php", Stmts: &pb.Stmts{Analyze: &pb.Analyze{Risk: &pb.Risk{Score: 0.2}}}},
	}
	layers := communityMapLayers(cm, files)

	churn := layerByKey(layers, "churn")
	require.NotNil(t, churn)
	assert.Equal(t, layerTints[3], churn.Tints["0"])
	assert.Equal(t, "40 commits this year", churn.Texts["0"])
	assert.Equal(t, layerTints[0], churn.Tints["2"])

	risk := layerByKey(layers, "risk")
	require.NotNil(t, risk)
	assert.Equal(t, map[string]string{"0": layerTints[3]}, risk.Tints, "a community without hotspots keeps its box")
	assert.Equal(t, "100% of its files are hotspots", risk.Texts["0"])

	bus := layerByKey(layers, "bus")
	require.NotNil(t, bus)
	assert.Equal(t, map[string]string{"0": layerTints[3], "1": layerTints[2]}, bus.Tints,
		"one person is the darkest; five people, or three commits, say nothing")

	split := layerByKey(layers, "split")
	require.NotNil(t, split)
	assert.Equal(t, map[string]string{"0": layerTints[3]}, split.Tints)

	// a layer tinting nothing is not offered
	cm.Communities[0].OwnerGroups = nil
	assert.Nil(t, layerByKey(communityMapLayers(cm, files), "split"))

	raw := communityMapLayersJSON(cm, files)
	var decoded []mapLayer
	require.NoError(t, json.Unmarshal([]byte(raw), &decoded))
	assert.False(t, strings.Contains(raw, "</"), "the JSON is embedded in a script element")
}
