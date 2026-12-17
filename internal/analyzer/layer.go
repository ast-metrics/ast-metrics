package analyzer

import (
	"fmt"
	"maps"
	"math"
	"slices"
)

// A layer is one value per unit of the code: the churn of each file, the
// complexity of each class, the hotspots of each community. Most of what the
// report says beyond a single metric comes from laying two layers over each
// other: the risk is where churn and complexity are both high.
//
// The unit is part of the layer. Values measured on one unit say little of a
// coarser one until they are aggregated, and how they are aggregated changes
// what they say (the modifiable areal unit problem): the worst file of a
// community grows with its size, the share of its files at risk does not. So
// a layer moves to a coarser unit only through Aggregate, which names how.

// LayerUnit names what a layer holds one value for.
type LayerUnit string

const (
	LayerFile      LayerUnit = "file"
	LayerClass     LayerUnit = "class"
	LayerCommunity LayerUnit = "community"
)

// Layer is a named value per unit, keyed by the id of the unit: the path of a
// file, the id of a community.
type Layer struct {
	Name string
	Unit LayerUnit
	// Ranked is true when the values are ranks in [0, 1] (see Rank) rather
	// than raw measures.
	Ranked bool
	Values map[string]float64
}

// NewLayer returns an empty layer.
func NewLayer(name string, unit LayerUnit) *Layer {
	return &Layer{Name: name, Unit: unit, Values: map[string]float64{}}
}

// Set gives a unit its value.
func (l *Layer) Set(key string, value float64) { l.Values[key] = value }

// Get returns the value of a unit, and whether it has one.
func (l *Layer) Get(key string) (float64, bool) {
	v, ok := l.Values[key]
	return v, ok
}

// Keys returns the units holding a value, sorted.
func (l *Layer) Keys() []string { return slices.Sorted(maps.Keys(l.Values)) }

// Rank returns the layer with every value replaced by its rank among the
// values of the units among accepts (every unit when among is nil), the way
// rankOf ranks: in (0, 1], ties sharing the middle of their ranks, zero kept
// at zero. Units left out of the population are ranked against it all the
// same: the tests take no rank from the code, but get one.
func (l *Layer) Rank(among func(key string) bool) *Layer {
	population := make([]float64, 0, len(l.Values))
	for key, v := range l.Values {
		if among == nil || among(key) {
			population = append(population, v)
		}
	}
	rank := rankOf(population)
	ranked := &Layer{Name: l.Name, Unit: l.Unit, Ranked: true, Values: make(map[string]float64, len(l.Values))}
	for key, v := range l.Values {
		ranked.Values[key] = rank(v)
	}
	return ranked
}

// Aggregation reduces the values of the units making up a coarser one.
type Aggregation struct {
	Name   string
	reduce func(values []float64) float64
	// keepsRanks is true when the aggregate of ranks is still a rank: the
	// worst of ranks is one of them, a share is not.
	keepsRanks bool
}

// AggregateMax keeps the worst unit: a file is as risky as its worst class.
var AggregateMax = Aggregation{Name: "max", keepsRanks: true, reduce: func(values []float64) float64 {
	return slices.Max(values)
}}

// AggregateShareAtLeast keeps the share of the units whose value reaches the
// threshold: the share of the files of a community that are hotspots, which,
// unlike the worst of them, does not grow with the size of the community.
func AggregateShareAtLeast(threshold float64) Aggregation {
	return Aggregation{Name: fmt.Sprintf("share >= %g", threshold), reduce: func(values []float64) float64 {
		n := 0
		for _, v := range values {
			if v >= threshold {
				n++
			}
		}
		return float64(n) / float64(len(values))
	}}
}

// Aggregate projects the layer onto a coarser unit: groupsOf gives the units
// of the coarser layer a unit belongs to (a file declaring classes of two
// communities belongs to both), and the aggregation reduces the values each
// coarser unit gathers. A unit belonging to none is dropped. The result is
// named after the layer and the aggregation, and stays ranked only when the
// aggregation keeps ranks.
func (l *Layer) Aggregate(unit LayerUnit, groupsOf func(key string) []string, by Aggregation) *Layer {
	gathered := map[string][]float64{}
	for _, key := range l.Keys() {
		for _, group := range groupsOf(key) {
			gathered[group] = append(gathered[group], l.Values[key])
		}
	}
	out := NewLayer(fmt.Sprintf("%s (%s)", l.Name, by.Name), unit)
	out.Ranked = l.Ranked && by.keepsRanks
	for group, values := range gathered {
		out.Values[group] = by.reduce(values)
	}
	return out
}

// Both lays two ranked layers of the same unit over each other and keeps
// where both are high: one minus the distance of the pair of ranks to the
// corner (1, 1), clamped to [0, 1], as churn-php scores a file. It is 1 only
// when both ranks are, and 0 as soon as the pair is 1 away from the corner:
// a file at the top of one layer and at the bottom of the other is not a
// hotspot. Only the units present in both layers are kept.
func Both(name string, a, b *Layer) *Layer {
	if a.Unit != b.Unit {
		panic(fmt.Sprintf("analyzer: cannot lay a %s layer over a %s layer", a.Unit, b.Unit))
	}
	if !a.Ranked || !b.Ranked {
		panic("analyzer: Both lays ranked layers only")
	}
	out := &Layer{Name: name, Unit: a.Unit, Ranked: true, Values: map[string]float64{}}
	for key, x := range a.Values {
		if y, ok := b.Values[key]; ok {
			out.Values[key] = nearCorner(x, y)
		}
	}
	return out
}

// nearCorner is one minus the distance from (x, y) to (1, 1), clamped to
// [0, 1].
func nearCorner(x, y float64) float64 {
	h, c := 1-clamp01(x), 1-clamp01(y)
	v := 1 - math.Sqrt(h*h+c*c)
	if math.IsNaN(v) {
		return 0
	}
	return clamp01(v)
}

// rankOf returns the rank of a value among the positive values, in (0, 1]:
// the share of them below it, plus half the share of them equal to it. Tied
// values take the middle of the ranks they share, so that the one commit most
// files received this year ranks as ordinary, not as the top of a list where
// it is the most common value. A unique largest value gets 1, and the rank
// does not depend on the order of the values.
//
// Zero is the absence of what is measured, and gets 0. It is also left out
// of the population: in a project where most files were not changed this
// year, a file changed once would otherwise rank above all of them.
func rankOf(values []float64) func(float64) float64 {
	sorted := make([]float64, 0, len(values))
	for _, v := range values {
		if v > 0 {
			sorted = append(sorted, v)
		}
	}
	slices.Sort(sorted)
	return func(x float64) float64 {
		if x <= 0 || len(sorted) == 0 {
			return 0
		}
		below, _ := slices.BinarySearch(sorted, x)
		notAbove, _ := slices.BinarySearchFunc(sorted, x, func(e, t float64) int {
			if e <= t {
				return -1
			}
			return 1
		})
		// a value above the whole population (a test ranked against the
		// code) is at its top, not past it
		return min(1, (float64(below)+float64(notAbove-below+1)/2)/float64(len(sorted)))
	}
}
