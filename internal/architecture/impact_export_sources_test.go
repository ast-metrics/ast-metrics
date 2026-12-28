package architecture

import (
	"fmt"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/stretchr/testify/require"
)

func TestImpactExportSources(t *testing.T) {
	g := &codegraph.Graph{Files: []codegraph.File{
		{Path: "a.go"}, {Path: "a_test.go"}, {Path: "b.test.ts", Test: true}, {Path: "c.tsx"},
	}}
	targets := []string{"a.go", "a_test.go", "b.go", "b.test.ts", "c.tsx", "z.ts"}
	require.Equal(t, []string{"a.go"}, goAPI.sources(g, targets))
	require.Equal(t, []string{"c.tsx"}, typeScriptAPI.sources(g, targets))
	require.Empty(t, goAPI.sources(nil, targets))
}

func BenchmarkImpactExportSources(b *testing.B) {
	g := &codegraph.Graph{Files: make([]codegraph.File, 100000)}
	for i := range g.Files {
		g.Files[i].Path = fmt.Sprintf("pkg/%06d.go", i)
	}
	targets := []string{"pkg/000000.go", "pkg/050000.go", "pkg/099999.go"}
	b.ReportAllocs()
	for b.Loop() {
		goAPI.sources(g, targets)
	}
}
