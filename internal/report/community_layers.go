package report

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/i18n"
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
	return quartileLegendForLanguage(i18n.Default(), what)
}

func quartileLegendForLanguage(tr *i18n.Translator, what string) []layerLegend {
	if tr == nil {
		tr = i18n.Default()
	}
	return []layerLegend{
		{layerTints[0], tr.T("report.community.layer.quartile.lowest")},
		{layerTints[1], tr.T("report.community.layer.quartile.second")},
		{layerTints[2], tr.T("report.community.layer.quartile.third")},
		{layerTints[3], tr.T("report.community.layer.quartile.highest", map[string]any{"what": what})},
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
	return communityMapLayersForLanguage(cm, files, nil)
}

func communityMapLayersForLanguage(cm *analyzer.CommunityMetrics, files []*pb.File, tr *i18n.Translator) []mapLayer {
	if tr == nil {
		tr = i18n.Default()
	}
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
	l := mapLayer{Key: "churn", Label: tr.T("report.community.layer.churn.label"), Note: tr.T("report.community.layer.churn.note"),
		Legend: quartileLegendForLanguage(tr, tr.T("report.community.layer.what.communities")), Tints: map[string]string{}, Texts: map[string]string{}}
	for _, id := range churn.Keys() {
		if tint := quartileTint(churn.Values[id]); tint != "" {
			l.Tints[id] = tint
			l.Texts[id] = tr.T("report.community.layer.churn.text", map[string]any{"n": byID[id].HistoryCommits})
		}
	}
	add(l)

	hotspots := analyzer.CommunityHotspotLayer(cm, files)
	ranked := hotspots.Rank(nil)
	l = mapLayer{Key: "risk", Label: tr.T("report.community.layer.risk.label"), Note: tr.T("report.community.layer.risk.note", map[string]any{"risk": fmt.Sprintf("%.1f", analyzer.RiskHotspot)}),
		Legend: quartileLegendForLanguage(tr, tr.T("report.community.layer.what.communities_hotspots")), Tints: map[string]string{}, Texts: map[string]string{}}
	for _, id := range ranked.Keys() {
		if tint := quartileTint(ranked.Values[id]); tint != "" {
			l.Tints[id] = tint
			l.Texts[id] = tr.T("report.community.layer.risk.text", map[string]any{"pct": fmt.Sprintf("%.0f", hotspots.Values[id]*100)})
		}
	}
	add(l)

	// The bus factor is a small count, read as it is: one person is the
	// darkest band, four or more people no band at all. A community changed
	// a handful of times has a bus factor of one whoever works on it.
	l = mapLayer{Key: "bus", Label: tr.T("report.community.layer.bus.label"), Note: tr.T("report.community.layer.bus.note", map[string]any{"min": busFactorMinCommits}),
		Legend: []layerLegend{{layerTints[1], tr.T("report.community.layer.legend.3people")}, {layerTints[2], tr.T("report.community.layer.legend.2people")}, {layerTints[3], tr.T("report.community.layer.legend.1person")}},
		Tints:  map[string]string{}, Texts: map[string]string{}}
	for _, c := range cm.Communities {
		if c.BusFactor < 1 || c.BusFactor > 3 || c.HistoryCommits < busFactorMinCommits {
			continue
		}
		l.Tints[c.ID] = layerTints[4-c.BusFactor]
		l.Texts[c.ID] = tr.T("report.community.layer.bus.text", map[string]any{"n": c.BusFactor})
	}
	add(l)

	l = mapLayer{Key: "split", Label: tr.T("report.community.layer.split.label"), Note: tr.T("report.community.layer.split.note"),
		Legend: []layerLegend{{layerTints[3], tr.T("report.community.layer.legend.split")}}, Tints: map[string]string{}, Texts: map[string]string{}}
	for _, c := range cm.Communities {
		if len(c.OwnerGroups) >= 2 {
			l.Tints[c.ID] = layerTints[3]
			l.Texts[c.ID] = tr.T("report.community.layer.split.text", map[string]any{"n": len(c.OwnerGroups)})
		}
	}
	add(l)
	return layers
}

// communityMapLayersJSON serialises the layers for the page. encoding/json
// escapes <, > and &, so the result is safe inside a script element.
func communityMapLayersJSON(cm *analyzer.CommunityMetrics, files []*pb.File) string {
	return communityMapLayersJSONForLanguage(cm, files, nil)
}

func communityMapLayersJSONForLanguage(cm *analyzer.CommunityMetrics, files []*pb.File, tr *i18n.Translator) string {
	out, err := json.Marshal(communityMapLayersForLanguage(cm, files, tr))
	if err != nil {
		return "[]"
	}
	return string(out)
}
