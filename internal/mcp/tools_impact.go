package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
	"github.com/mark3labs/mcp-go/mcp"
)

func changeImpactTool() mcp.Tool {
	return mcp.NewTool("get_change_impact",
		mcp.WithDescription("Find tests and dependent files before editing one file, or review the current Git diff. Each path points from a dependent to a target. Results are static suggestions. No tests run. Call again after editing to see current results."),
		mcp.WithString("file", mcp.Description("One source path, from the root of the repository as the results write it. Omit to inspect the diff.")),
		mcp.WithString("base", mcp.Description("For a diff only. Defaults to HEAD. A branch uses its merge base with HEAD.")),
		mcp.WithNumber("limit", mcp.Description("Results per section, from 1 to 50. Default 10.")),
		mcp.WithToolAnnotation(mcp.ToolAnnotation{Title: "Find affected code and tests", ReadOnlyHint: mcp.ToBoolPtr(true)}))
}

func handleChangeImpact(svc *AnalysisService) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		var names []string
		root := svc.root()
		if raw, ok := args["file"]; ok {
			file, valid := raw.(string)
			if !valid || !filepath.IsLocal(file) || filepath.Clean(file) == "." || strings.ContainsRune(file, 0) {
				return mcp.NewToolResultError("Choose a file inside the project, using a relative path."), nil
			}
			names = []string{file}
			// Results are written from the root of the repository, which is
			// not where the configured sources start.
			if r, err := repo.Open(root); err == nil {
				if _, err := os.Stat(filepath.Join(r.Root, file)); err == nil {
					root = r.Root
				}
			}
		}
		base := ""
		if raw, ok := args["base"]; ok {
			value, valid := raw.(string)
			if !valid || value == "" || strings.HasPrefix(value, "-") || len(names) > 0 {
				return mcp.NewToolResultError("Use either a relative file path or a Git base such as HEAD."), nil
			}
			base = value
		}
		limit := 10
		if raw, ok := args["limit"]; ok {
			value, valid := raw.(float64)
			if !valid || value < 1 || value > 50 || float64(int(value)) != value {
				return mcp.NewToolResultError("Use a whole number from 1 to 50 for limit."), nil
			}
			limit = int(value)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		impact, err := architecture.FileImpact(root, names, base, 0, false)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Cannot calculate impact: %v", err)), nil
		}
		return mcp.NewToolResultJSON(map[string]any{
			"base": impact.Base, "targets": section(impact.Targets, limit), "skipped": section(impact.Skipped, limit),
			"direct": section(impact.Direct, limit), "indirect": section(impact.Indirect, limit), "tests": section(impact.Tests, limit),
			"goExports": section(impact.GoExports, limit), "typeScriptExports": section(impact.TypeScriptExports, limit),
			"goExportsSkipped": section(impact.GoExportsSkipped, limit), "typeScriptExportsSkipped": section(impact.TypeScriptExportsSkipped, limit),
			"testsExecuted": false, "note": "Static paths can miss dynamic calls. Each section shows at most the requested limit.",
		})
	}
}

func section[T any](items []T, limit int) map[string]any {
	n := min(len(items), limit)
	return map[string]any{"items": append([]T{}, items[:n]...), "total": len(items), "omitted": len(items) - n}
}
