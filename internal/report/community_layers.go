package report

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// layerTints fill a community box, from the lowest band of a layer to the
// highest: four steps of one sequential ramp (ColorBrewer YlOrRd, its light
// end), light enough for the dark labels of the box to stay readable on the
// darkest. A community outside every band keeps its white box.
var layerTints = []string{"#ffffcc", "#ffeda0", "#fed976", "#feb24c"}

// busFactorMinCommits is the number of commits of the year from which the
// bus factor of a community is tinted.
const busFactorMinCommits = 10

// mapLayer is one way to tint the community map: the fill and the words of
// each community it says something about, keyed by community id.
type mapLayer struct {
	Key    string            `json:"key"`
	Label  string            `json:"label"`
	Note   string            `json:"note"`
	Legend []layerLegend     `json:"legend"`
	Tints  map[string]string `json:"tints"`
	Texts  map[string]string `json:"texts"`
}

type layerLegend struct {
	Tint  string `json:"tint"`
	Label string `json:"label"`
}

// quartileLegend names the bands of a ranked layer.
func quartileLegend(what string) []layerLegend {
	return []layerLegend{
		{layerTints[0], "lowest quarter"},
		{layerTints[1], "second quarter"},
		{layerTints[2], "third quarter"},
		{layerTints[3], "highest quarter of the " + what},
	}
}

// quartileTint gives the tint of a rank: none at 0, then one band per
// quarter, (0, 0.25] the first, (0.75, 1] the last.
func quartileTint(rank float64) string {
	if rank <= 0 {
		return ""
	}
	return layerTints[min(3, max(0, int(math.Ceil(rank*4))-1))]
}

// communityMapLayers lays out the layers the map can be tinted with. Every
// layer reads the history: there is none without it. A layer tinting no
// community is left out.
func communityMapLayers(cm *analyzer.CommunityMetrics, files []*pb.File) []mapLayer {
	layers := []mapLayer{}
	if cm == nil || !cm.HistoryAvailable || cm.HistoryCommits == 0 {
		return layers
	}
	byID := map[string]*analyzer.Community{}
	for _, c := range cm.Communities {
		byID[c.ID] = c
	}
	add := func(l mapLayer) {
		if len(l.Tints) > 0 {
			layers = append(layers, l)
		}
	}

	churn := analyzer.CommunityChurnLayer(cm)
	l := mapLayer{Key: "churn", Label: "Churn", Note: "Commits of the year touching the community, ranked across the communities.",
		Legend: quartileLegend("communities"), Tints: map[string]string{}, Texts: map[string]string{}}
	for _, id := range churn.Keys() {
		if tint := quartileTint(churn.Values[id]); tint != "" {
			l.Tints[id] = tint
			l.Texts[id] = fmt.Sprintf("%d commit%s this year", byID[id].HistoryCommits, pluralS(byID[id].HistoryCommits))
		}
	}
	add(l)

	hotspots := analyzer.CommunityHotspotLayer(cm, files)
	ranked := hotspots.Rank(nil)
	l = mapLayer{Key: "risk", Label: "Risk", Note: fmt.Sprintf("Share of the files of the community that are hotspots (a risk of %.1f or more), ranked across the communities that hold any.", analyzer.RiskHotspot),
		Legend: quartileLegend("communities with hotspots"), Tints: map[string]string{}, Texts: map[string]string{}}
	for _, id := range ranked.Keys() {
		if tint := quartileTint(ranked.Values[id]); tint != "" {
			l.Tints[id] = tint
			l.Texts[id] = fmt.Sprintf("%.0f%% of its files are hotspots", hotspots.Values[id]*100)
		}
	}
	add(l)

	// The bus factor is a small count, read as it is: one person is the
	// darkest band, four or more people no band at all. A community changed
	// a handful of times has a bus factor of one whoever works on it.
	l = mapLayer{Key: "bus", Label: "Bus factor", Note: fmt.Sprintf("The fewest people who made half of the commits touching the community, for the communities changed %d times or more this year.", busFactorMinCommits),
		Legend: []layerLegend{{layerTints[1], "3 people"}, {layerTints[2], "2 people"}, {layerTints[3], "1 person"}},
		Tints:  map[string]string{}, Texts: map[string]string{}}
	for _, c := range cm.Communities {
		if c.BusFactor < 1 || c.BusFactor > 3 || c.HistoryCommits < busFactorMinCommits {
			continue
		}
		l.Tints[c.ID] = layerTints[4-c.BusFactor]
		l.Texts[c.ID] = fmt.Sprintf("bus factor %d", c.BusFactor)
	}
	add(l)

	l = mapLayer{Key: "split", Label: "Split", Note: "Communities the people changing them split between groups who never touch the same files.",
		Legend: []layerLegend{{layerTints[3], "split between groups"}}, Tints: map[string]string{}, Texts: map[string]string{}}
	for _, c := range cm.Communities {
		if len(c.OwnerGroups) >= 2 {
			l.Tints[c.ID] = layerTints[3]
			l.Texts[c.ID] = fmt.Sprintf("%d groups who never touch the same files", len(c.OwnerGroups))
		}
	}
	add(l)
	return layers
}

// communityMapLayersJSON serialises the layers for the page. encoding/json
// escapes <, > and &, so the result is safe inside a script element.
func communityMapLayersJSON(cm *analyzer.CommunityMetrics, files []*pb.File) string {
	out, err := json.Marshal(communityMapLayers(cm, files))
	if err != nil {
		return "[]"
	}
	return string(out)
}
