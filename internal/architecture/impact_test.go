package architecture

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/stretchr/testify/require"
)

func TestImpactDiamondWithCycle(t *testing.T) {
	g := &codegraph.Graph{
		Files:   []codegraph.File{{Path: "a"}, {Path: "b"}, {Path: "c"}, {Path: "d"}, {Path: "test", Test: true}},
		Imports: map[string][]string{"a": {"d"}, "b": {"a"}, "c": {"a"}, "d": {"c", "b"}, "test": {"d"}},
	}
	got := traceImpact(g, nil, []string{"z", "a", "a", "x"}, 0)
	require.Equal(t, []string{"a"}, got.Targets)
	require.Equal(t, []string{"x", "z"}, got.Skipped)
	require.Len(t, got.Direct, 2)
	require.Equal(t, "b", got.Direct[0].File)
	require.Equal(t, "c", got.Direct[1].File)
	require.Len(t, got.Indirect, 1)
	require.Equal(t, []string{"d", "b", "a"}, got.Indirect[0].Path)
	require.Len(t, got.Tests, 1)
	require.Equal(t, []string{"test", "d", "b", "a"}, got.Tests[0].Path)
	limited := traceImpact(g, nil, []string{"a"}, 1)
	require.Equal(t, got.Direct, limited.Direct)
	require.Empty(t, limited.Indirect)
	require.Empty(t, limited.Tests)
	multiple := traceImpact(g, nil, []string{"a", "d"}, 0)
	require.Equal(t, []string{"test", "d"}, multiple.Tests[0].Path)
	require.Empty(t, multiple.Indirect)
}

func TestImpactNeverJoinsPathsAcrossRevisions(t *testing.T) {
	base := &codegraph.Graph{Files: []codegraph.File{{Path: "a"}, {Path: "b"}, {Path: "removed"}}, Imports: map[string][]string{"b": {"a"}, "removed": {"a"}}}
	working := &codegraph.Graph{Files: []codegraph.File{{Path: "b"}, {Path: "c"}}, Imports: map[string][]string{"c": {"b"}}}
	got := traceImpact(working, base, []string{"a"}, 0)
	require.Equal(t, []ImpactPath{{File: "b", Path: []string{"b", "a"}, Snapshot: "base"}}, got.Direct)
	require.Empty(t, got.Indirect)
}
