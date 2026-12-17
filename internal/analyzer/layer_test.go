package analyzer

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRankKeepsTheUnitAndRanksAgainstThePopulation(t *testing.T) {
	l := NewLayer("commits", LayerFile)
	l.Set("a", 1)
	l.Set("b", 3)
	l.Set("c", 0)
	l.Set("a_test", 9)

	ranked := l.Rank(func(key string) bool { return key != "a_test" })
	assert.True(t, ranked.Ranked)
	assert.Equal(t, LayerFile, ranked.Unit)
	assert.False(t, l.Ranked, "ranking returns a new layer")
	assert.InDelta(t, 0.5, ranked.Values["a"], 1e-9)
	assert.InDelta(t, 1, ranked.Values["b"], 1e-9)
	assert.Equal(t, 0.0, ranked.Values["c"])
	// left out of the population, ranked against it all the same
	assert.InDelta(t, 1, ranked.Values["a_test"], 1e-9)
	assert.Equal(t, []string{"a", "a_test", "b", "c"}, ranked.Keys())
}

func TestAggregateNamesHowItReduces(t *testing.T) {
	l := NewLayer("risk", LayerFile)
	for key, v := range map[string]float64{"x/a": 0.9, "x/b": 0.1, "x/c": 0.2, "y/a": 0.75, "both": 0.8, "orphan": 1} {
		l.Set(key, v)
	}
	l.Ranked = true
	groups := map[string][]string{"x/a": {"x"}, "x/b": {"x"}, "x/c": {"x"}, "y/a": {"y"}, "both": {"x", "y"}}
	groupsOf := func(key string) []string { return groups[key] }

	share := l.Aggregate(LayerCommunity, groupsOf, AggregateShareAtLeast(0.7))
	assert.Equal(t, LayerCommunity, share.Unit)
	assert.Equal(t, "risk (share >= 0.7)", share.Name)
	assert.False(t, share.Ranked, "a share of ranks is not a rank")
	assert.InDelta(t, 2.0/4, share.Values["x"], 1e-9)
	assert.InDelta(t, 1, share.Values["y"], 1e-9)
	_, kept := share.Get("orphan")
	assert.False(t, kept, "a unit in no group is dropped")

	worst := l.Aggregate(LayerCommunity, groupsOf, AggregateMax)
	assert.Equal(t, "risk (max)", worst.Name)
	assert.True(t, worst.Ranked, "the worst of ranks is a rank")
	assert.InDelta(t, 0.9, worst.Values["x"], 1e-9)
	assert.InDelta(t, 0.8, worst.Values["y"], 1e-9)
}

func TestBothIsHighOnlyWhereBothLayersAre(t *testing.T) {
	a := &Layer{Name: "churn", Unit: LayerFile, Ranked: true, Values: map[string]float64{"hot": 1, "busy": 1, "calm": 0.1, "alone": 1}}
	b := &Layer{Name: "complexity", Unit: LayerFile, Ranked: true, Values: map[string]float64{"hot": 0.9, "busy": 0, "calm": 1}}
	both := Both("risk", a, b)
	assert.InDelta(t, 0.9, both.Values["hot"], 1e-9)
	assert.Equal(t, 0.0, both.Values["busy"])
	assert.InDelta(t, 0.1, both.Values["calm"], 1e-9)
	_, ok := both.Get("alone")
	assert.False(t, ok, "only the units of both layers are kept")

	assert.Panics(t, func() { Both("x", a, &Layer{Unit: LayerCommunity, Ranked: true}) })
	assert.Panics(t, func() { Both("x", a, &Layer{Unit: LayerFile}) })
}
