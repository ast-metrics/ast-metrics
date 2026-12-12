package mcp

import (
	"context"
	"fmt"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/mark3labs/mcp-go/mcp"
)

func getArchitectureTool() mcp.Tool {
	return mcp.NewTool("get_architecture",
		mcp.WithDescription("Read the architecture of the project from its imports: the components (directories) and the layers they form, the rule every new import must follow, the dependencies that already break it, and the architecture smells found (cyclic dependency, hub-like dependency, unstable dependency, god component, unstable interface). Call it before writing code that adds an import between two directories, to know which way a dependency may point. It also says when your own instructions (CLAUDE.md, AGENTS.md, the rules of Cursor or Copilot) name paths that are gone, or hold architecture rules the code has moved away from: where they disagree with the code, the code is right."),
		mcp.WithToolAnnotation(mcp.ToolAnnotation{
			Title:        "Get Architecture",
			ReadOnlyHint: mcp.ToBoolPtr(true),
		}),
	)
}

func checkArchitectureChangeTool() mcp.Tool {
	return mcp.NewTool("check_architecture_change",
		mcp.WithDescription("Say what the code as it stands, uncommitted work included, changed in the architecture since a revision: new dependencies between components, new cycles with the imports that close them and the way back, dependencies and cycles that are gone, and the count of dependencies against the layers before and after. Call it after a change and before calling it done: when it reports a new cycle, move the code instead of keeping the import. It also lists the lines the change wrote that already exist elsewhere in the project, with the file and line of the original: reuse it instead of keeping a copy. It reads the imports only and takes about a second."),
		mcp.WithString("since", mcp.Description("Revision to compare with: HEAD (default) for the uncommitted work, or a branch or commit for a whole pull request")),
		mcp.WithToolAnnotation(mcp.ToolAnnotation{
			Title:        "Check Architecture Change",
			ReadOnlyHint: mcp.ToBoolPtr(true),
		}),
	)
}

func (s *AnalysisService) root() string {
	if len(s.config.SourcesToAnalyzePath) > 0 {
		return s.config.SourcesToAnalyzePath[0]
	}
	return "."
}

func handleGetArchitecture(svc *AnalysisService) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		read, err := architecture.Read(svc.root(), architecture.Options{})
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("The architecture could not be read: %v", err)), nil
		}
		result := map[string]any{"verdict": read.Lead, "insight": read.Insight, "size": read.Size, "rules": read.Rules, "smells": read.Smells}
		// What the instructions of the assistant get wrong is said to it:
		// it follows them before it follows the code.
		if len(read.Stale) > 0 {
			result["staleInstructions"] = read.Stale
		}
		if len(read.Drift) > 0 {
			result["outdatedRules"] = read.Drift
		}
		return safeToolResultJSON(result)
	}
}

func handleCheckArchitectureChange(svc *AnalysisService) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		since := ""
		if args := request.GetArguments(); args != nil {
			if v, ok := args["since"].(string); ok {
				since = v
			}
		}
		change, err := architecture.Check(svc.root(), since)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("The change could not be read: %v", err)), nil
		}
		return safeToolResultJSON(change)
	}
}
