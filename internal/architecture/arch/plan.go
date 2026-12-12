package arch

import "sort"

// Step is one move of a plan: dependencies to cut, and what cutting them
// frees.
type Step struct {
	// Edges are indexes in View.Edges.
	Edges   []int `json:"edges"`
	Imports int   `json:"imports"`
	// Freed counts the components that leave their cycle with this step,
	// and Left those still caught after it.
	Freed int `json:"freed"`
	Left  int `json:"left"`
}

// tangled counts the nodes caught in a cycle once some edges are set aside.
func (v *View) tangled(without map[int]bool) int {
	out := make([][]int, len(v.Nodes))
	for i, e := range v.Edges {
		if !without[i] {
			out[e.From] = append(out[e.From], e.To)
		}
	}
	caught := 0
	_, groups := components(len(v.Nodes), out)
	for _, g := range groups {
		if len(g) > 1 {
			caught += len(g)
		}
	}
	return caught
}

// Plan orders the dependencies that run against the layers into steps,
// one per component they start from, since that is where the code has to
// move. The best bargain comes first: the component whose cuts free the
// most components per import.
func (v *View) Plan(l *Layers) []Step {
	groups := map[int][]int{}
	var sources []int
	for i, e := range v.Edges {
		if l.Back[i] {
			if groups[e.From] == nil {
				sources = append(sources, e.From)
			}
			groups[e.From] = append(groups[e.From], i)
		}
	}
	sort.Ints(sources)
	cost := func(source int) int {
		total := 0
		for _, e := range groups[source] {
			total += v.Edges[e].Imports
		}
		return total
	}
	cut := map[int]bool{}
	left := v.tangled(cut)
	var steps []Step
	for len(sources) > 0 {
		best, bestGain := -1, -1
		for k, source := range sources {
			for _, e := range groups[source] {
				cut[e] = true
			}
			gain := left - v.tangled(cut)
			for _, e := range groups[source] {
				delete(cut, e)
			}
			if best < 0 || gain*cost(sources[best]) > bestGain*cost(source) || gain*cost(sources[best]) == bestGain*cost(source) && cost(source) < cost(sources[best]) {
				best, bestGain = k, gain
			}
		}
		source := sources[best]
		for _, e := range groups[source] {
			cut[e] = true
		}
		left -= bestGain
		edges := append([]int(nil), groups[source]...)
		sort.SliceStable(edges, func(i, j int) bool { return v.Edges[edges[i]].Imports > v.Edges[edges[j]].Imports })
		steps = append(steps, Step{Edges: edges, Imports: cost(source), Freed: bestGain, Left: left})
		sources = append(sources[:best], sources[best+1:]...)
	}
	return steps
}
