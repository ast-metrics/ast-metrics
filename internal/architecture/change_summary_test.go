package architecture

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/stretchr/testify/require"
)

func TestArchitectureSummary(t *testing.T) {
	c := Change{Since: "main", Sha: "1234567890"}
	require.Contains(t, c.Markdown(), "No component changes detected")
	for range 9 {
		c.Facts = append(c.Facts, arch.Fact{Kind: arch.Untangled, From: "api", To: "db", Samples: [][2]string{{"api/`a\n.go", "db"}}})
	}
	text := c.Markdown()
	require.Contains(t, text, "1 more change")
	require.Contains(t, text, "Cycle broken")
	require.Contains(t, text, "Before `` api/`a .go ``")
}
