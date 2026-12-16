package analyzer

import pb "github.com/ast-metrics/ast-metrics/pb"

// The community map can be tinted by a layer measured on the communities.
// The values are taken on the community itself when it has its own measure
// (the commits touching it), and aggregated from its files, by a named
// aggregation, when it has none (the risk).

// CommunityChurnLayer ranks the communities by the commits of the year
// touching them, each commit counted once per community: the busiest gets 1,
// a community nobody changed 0.
func CommunityChurnLayer(cm *CommunityMetrics) *Layer {
	churn := NewLayer("commits of the year", LayerCommunity)
	if cm == nil {
		return churn
	}
	for _, c := range cm.Communities {
		churn.Set(c.ID, float64(c.HistoryCommits))
	}
	return churn.Rank(nil)
}

// CommunityHotspotLayer gives each community the share of its files that are
// hotspots (a risk of RiskHotspot or more). A share rather than the worst
// file: the worst file of a community grows with its size, and the largest
// communities would all look at risk. Only the files placed in a community
// count, a file belonging to each community its units were placed in.
func CommunityHotspotLayer(cm *CommunityMetrics, files []*pb.File) *Layer {
	if cm == nil {
		cm = &CommunityMetrics{}
	}
	risk := NewLayer("risk", LayerFile)
	for _, file := range files {
		if file == nil || file.GetIsTest() || len(cm.FileCommunities[file.Path]) == 0 {
			continue
		}
		risk.Set(file.Path, file.GetStmts().GetAnalyze().GetRisk().GetScore())
	}
	return risk.Aggregate(LayerCommunity, func(path string) []string { return cm.FileCommunities[path] }, AggregateShareAtLeast(RiskHotspot))
}
