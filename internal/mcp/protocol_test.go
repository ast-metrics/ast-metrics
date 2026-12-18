package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// expectedTools lists every tool the MCP server must advertise. Renaming or
// dropping one breaks the clients configured against ast-metrics.
var expectedTools = []string{
	"analyze_project",
	"get_file_metrics",
	"find_risky_code",
	"find_complex_code",
	"get_dependencies",
	"get_coupling",
	"who_uses",
	"get_communities",
	"get_test_quality",
	"list_components",
	"get_architecture",
	"check_architecture_change",
	"get_change_impact",
}

// roundTrip sends a JSON-RPC request through the server and decodes the result
// payload into dst. It asserts the server answered with a response, not an error.
func roundTrip(t *testing.T, s *server.MCPServer, request any, dst any) {
	t.Helper()

	raw, err := json.Marshal(request)
	require.NoError(t, err)

	reply := s.HandleMessage(context.Background(), raw)
	encoded, err := json.Marshal(reply)
	require.NoError(t, err)

	response, ok := reply.(mcp.JSONRPCResponse)
	require.True(t, ok, "expected a JSON-RPC response, got %T: %s", reply, encoded)

	result, err := json.Marshal(response.Result)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(result, dst))
}

func TestServerHandshakeAndToolList(t *testing.T) {
	s := NewMCPServer("1.2.3", nil, nil)

	var initialized mcp.InitializeResult
	roundTrip(t, s, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": mcp.LATEST_PROTOCOL_VERSION,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "test", "version": "1"},
		},
	}, &initialized)

	assert.Equal(t, "ast-metrics", initialized.ServerInfo.Name)
	assert.Equal(t, "1.2.3", initialized.ServerInfo.Version)
	assert.NotNil(t, initialized.Capabilities.Tools, "tool capability must be advertised")
	assert.Contains(t, initialized.Instructions, "ast-metrics")

	var listed mcp.ListToolsResult
	roundTrip(t, s, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	}, &listed)

	names := make(map[string]mcp.Tool, len(listed.Tools))
	for _, tool := range listed.Tools {
		names[tool.Name] = tool
	}
	assert.Len(t, listed.Tools, len(expectedTools))

	for _, name := range expectedTools {
		tool, found := names[name]
		if !assert.True(t, found, "tool %s is not advertised", name) {
			continue
		}
		assert.NotEmpty(t, tool.Description, "tool %s has no description", name)
		assert.Equal(t, "object", tool.InputSchema.Type, "tool %s has no object input schema", name)
	}

	// Every tool reads the code base; none of them may be announced as mutating.
	for _, tool := range listed.Tools {
		require.NotNil(t, tool.Annotations.ReadOnlyHint, "tool %s has no read-only hint", tool.Name)
		assert.True(t, *tool.Annotations.ReadOnlyHint, "tool %s is not read-only", tool.Name)
	}
}

func TestServerRejectsUnknownTool(t *testing.T) {
	s := NewMCPServer("1.2.3", nil, nil)

	raw, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": "no_such_tool"},
	})
	require.NoError(t, err)

	reply := s.HandleMessage(context.Background(), raw)
	_, ok := reply.(mcp.JSONRPCError)
	assert.True(t, ok, "expected a JSON-RPC error, got %T", reply)
}
