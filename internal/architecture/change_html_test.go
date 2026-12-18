package architecture

import (
	"bytes"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/stretchr/testify/require"
)

func TestArchitectureChangeHTML(t *testing.T) {
	var out bytes.Buffer
	c := Change{Since: "main", Sha: "0123456789"}
	require.NoError(t, c.WriteHTML(&out))
	require.Contains(t, out.String(), "No component changes detected")
	require.NotContains(t, out.String(), "<article ")
	out.Reset()
	const unsafe = "</textarea><script>alert(1)</script>"
	c.Facts = []arch.Fact{
		{Kind: arch.Component, From: unsafe, Uses: []string{"orders"}},
		{Kind: arch.Untangled, From: "inventory", To: "warehouse", Imports: 1, Samples: [][2]string{{"inventory/reserve.ts", "warehouse/stock.ts"}}},
	}
	require.NoError(t, c.WriteHTML(&out))
	require.NotContains(t, out.String(), unsafe)
	require.Contains(t, out.String(), "&lt;script&gt;")
	require.Contains(t, out.String(), "Before · 1 import")
	require.Contains(t, out.String(), "Cycle broken")
}

func TestArchitectureVisualChanges(t *testing.T) {
	f := arch.Fact{Kind: arch.Cycle, From: "api", To: "checkout", NewTarget: true, ReturnSteps: []arch.ReturnStep{
		{From: "checkout", To: "orders", After: true},
		{From: "orders", To: "api", Before: true, After: true},
	}}
	panels := panelFor(f).Diagrams
	require.Len(t, panels[0].Links, 1)
	require.Len(t, panels[0].Nodes, 2)
	require.Len(t, panels[1].Nodes, 3)
	require.Len(t, panels[1].Links, 3)
	require.Equal(t, "risk", panels[1].Links[1].State)
	f = arch.Fact{Kind: arch.Untangled, From: "api", To: "orders", ReturnSteps: []arch.ReturnStep{{From: "orders", To: "api", Before: true, After: true}}}
	panels = panelFor(f).Diagrams
	require.Len(t, panels[0].Links, 2)
	require.Len(t, panels[1].Links, 1)
	require.Equal(t, "removed", panels[0].Links[0].State)
}
