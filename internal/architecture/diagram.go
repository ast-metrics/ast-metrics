package architecture

import (
	"fmt"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/render"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Diagram exports the current dependency map without reading Git history
// or building the full interactive report.
func Diagram(path, format string) (string, error) {
	r, err := repo.Open(path)
	if err != nil {
		return "", err
	}
	graph, err := r.Tree()
	if err != nil {
		return "", err
	}
	model := arch.Build(graph, arch.Options{})
	if len(model.Files) == 0 {
		return "", fmt.Errorf("no source file found in %s", r.Root)
	}
	view := model.Map("", budget)
	layers := view.Layers()
	switch format {
	case "svg":
		return render.Layout(view, layers).SVG(true) + "\n", nil
	case "mermaid":
		return render.Mermaid(view, layers, nil, nil), nil
	default:
		return "", fmt.Errorf("unknown diagram format %q", format)
	}
}
