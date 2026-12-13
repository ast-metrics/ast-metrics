package golang

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine/syntaxtest"
)

// One case per syntax Go gained since generics, with the version that added it.
func TestModernGoSyntaxIsUnderstood(t *testing.T) {
	syntaxtest.Run(t, &GolangRunner{}, grammar(), []syntaxtest.Case{
		{
			Name: "type parameters on a function (1.18)",
			Code: `package store

func Keys[K comparable, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}`,
			Functions: []string{"Keys"},
		},
		{
			Name: "type parameters on a type and its methods (1.18)",
			Code: `package store

type Stack[T any] struct {
	items []T
}

func (s *Stack[T]) Push(item T) {
	s.items = append(s.items, item)
}

func (s *Stack[T]) Pop() (T, bool) {
	var zero T
	if len(s.items) == 0 {
		return zero, false
	}
	item := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return item, true
}`,
			Classes:   []string{"Stack"},
			Functions: []string{"Push", "Pop"},
		},
		{
			Name: "type set constraint (1.18)",
			Code: `package store

type Number interface {
	~int | ~int64 | ~float64
}

func Sum[T Number](values []T) T {
	var total T
	for _, value := range values {
		total += value
	}
	return total
}`,
			Functions: []string{"Sum"},
		},
		{
			Name: "range over an integer (1.22)",
			Code: `package store

func Repeat(times int) []int {
	var out []int
	for i := range times {
		out = append(out, i)
	}
	return out
}`,
			Functions: []string{"Repeat"},
		},
		{
			Name: "range over a function (1.23)",
			Code: `package store

import "iter"

func Count(seq iter.Seq2[string, int]) int {
	total := 0
	for _, n := range seq {
		total += n
	}
	return total
}

func Evens(limit int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := range limit {
			if i%2 == 0 && !yield(i) {
				return
			}
		}
	}
}`,
			Functions: []string{"Count", "Evens"},
		},
		{
			Name: "generic type alias (1.24)",
			Code: `package store

type Pairs[K comparable, V any] = map[K][]V

func Group[K comparable, V any](items []V, key func(V) K) Pairs[K, V] {
	groups := Pairs[K, V]{}
	for _, item := range items {
		groups[key(item)] = append(groups[key(item)], item)
	}
	return groups
}`,
			Functions: []string{"Group"},
		},
	})
}
