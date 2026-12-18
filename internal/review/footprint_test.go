package review

import (
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/stretchr/testify/assert"
)

func TestTheFootprintIsToldAsFindingsAndALine(t *testing.T) {
	footprint := &analyzer.CommunityFootprint{
		Granularity: analyzer.GranularityClass,
		Touched: []analyzer.TouchedCommunity{
			{ID: "0", Name: "Billing", UnitCount: 3, Files: []string{"src/Billing/Invoice.php"}},
			{ID: "1", Name: "Shipping", UnitCount: 1, Files: []string{"src/Shipping/Parcel.php"}},
			{ID: "shared", Name: "Shared kernel (Money)", Shared: true, UnitCount: 2},
		},
		Crossings: []analyzer.CommunityCrossing{{
			From: "Billing", To: "Shipping", FromID: "0", ToID: "1", Weight: 4, CarrierCount: 4, Mutual: true,
			Carriers: []analyzer.UnitLinkExport{{From: "Invoice", To: "Parcel", Weight: 1}},
			File:     "src/Billing/Invoice.php", Line: 7,
		}},
		Together: []analyzer.CommunityPair{
			{A: "Billing", B: "Shipping", AID: "0", BID: "1", CommitsA: 25, CommitsB: 14, Verdict: analyzer.PairUnprecedented},
		},
		Pairs: 1, Unprecedented: 1, HistoryAvailable: true,
	}
	findings := FootprintFindings(footprint)
	assert.Len(t, findings, 2)
	assert.Equal(t, "community.crossing", findings[0].Rule)
	assert.Equal(t, "src/Billing/Invoice.php", findings[0].File)
	assert.Equal(t, 7, findings[0].Line)
	assert.Equal(t, "Billing now depends on Shipping, which it did not use before: Invoice uses Parcel, 3 more. Shipping already depended on Billing: the two now depend on each other.", findings[0].Message)
	assert.Equal(t, "community.unprecedented", findings[1].Rule)
	assert.Equal(t, "src/Billing/Invoice.php", findings[1].File)
	assert.Contains(t, findings[1].Message, "touches Billing and Shipping together, which no commit did this year (25 and 14 commits touched each)")

	result := Result{Footprint: footprint}
	result.AppendFindings(findings)
	assert.Contains(t, result.Text(5), "Communities touched: Billing (3 classes), Shipping (1), the shared kernel (2).")
	assert.Equal(t, 2, result.Summary.Low)
	assert.Nil(t, FootprintFindings(nil))
}

func TestAFamiliarChangeSaysTheHistoryAgrees(t *testing.T) {
	result := Result{Footprint: &analyzer.CommunityFootprint{
		Granularity: analyzer.GranularityNamespace,
		Touched:     []analyzer.TouchedCommunity{{ID: "0", Name: "api", UnitCount: 2}, {ID: "1", Name: "store", UnitCount: 1}},
		Together:    []analyzer.CommunityPair{{A: "api", B: "store", Commits: 12, Verdict: analyzer.PairFamiliar}},
		Pairs:       1, Familiar: 1, HistoryAvailable: true,
	}}
	text := result.Markdown(5)
	assert.True(t, strings.Contains(text, "Communities touched: api (2 packages), store (1)."), text)
	assert.Contains(t, text, "1 of 1 pairs of these communities also changed together earlier this year.")
	assert.Empty(t, FootprintFindings(result.Footprint))

	result.Footprint.Touched = result.Footprint.Touched[:1]
	result.Footprint.Touched[0].UnitCount = 1
	assert.Contains(t, result.Text(5), "Communities touched: api (1 package).")
}
