package arch

import (
	"math/rand"
	"testing"
)

func upward(w [][]int, seq []int) int {
	c := 0
	for i, lo := range seq {
		for _, hi := range seq[i+1:] {
			c += w[lo][hi]
		}
	}
	return c
}

// The greedy order is checked against the exhaustive one on random tangles.
func TestOrderGreedyStaysCloseToExact(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	worse, sumExact, sumGreedy := 0, 0, 0
	for round := 0; round < 200; round++ {
		k := 4 + rng.Intn(9)
		w := make([][]int, k)
		for i := range w {
			w[i] = make([]int, k)
			for j := range w[i] {
				if i != j && rng.Intn(3) == 0 {
					w[i][j] = 1 + rng.Intn(9)
				}
			}
		}
		exact, greedy := upward(w, orderExact(w)), upward(w, orderGreedy(w))
		if greedy < exact {
			t.Fatalf("greedy %d beats exact %d: exact is wrong", greedy, exact)
		}
		if greedy > exact {
			worse++
		}
		sumExact += exact
		sumGreedy += greedy
	}
	t.Logf("greedy worse in %d/200, total %d vs exact %d", worse, sumGreedy, sumExact)
	if sumGreedy*100 > sumExact*110 {
		t.Fatalf("greedy is more than 10%% above exact: %d vs %d", sumGreedy, sumExact)
	}
}
