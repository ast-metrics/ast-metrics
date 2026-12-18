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
