package harness

import (
	"fmt"
	"sort"
)

// MCPServer is one MCP server started inside the sandbox.
type MCPServer struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

// mcpCatalog maps the names skills list in mcpTools to the command that starts
// them in the skill images (versions are pinned in versions.yaml).
var mcpCatalog = map[string]MCPServer{
	"playwright-mcp": {Command: "mcp-server-playwright", Args: []string{"--headless"}},
	"openapi":        {Command: "qa-openapi-tool", Args: []string{"mcp"}},
	"serena":         {Command: "serena", Args: []string{"start-mcp-server", "--project", "."}},
}

// MCPServers returns the servers for the names, sorted and de-duplicated. An
// unknown name is an error: a skill must not silently lose a tool.
func MCPServers(names []string) (map[string]MCPServer, error) {
	out := map[string]MCPServer{}
	for _, n := range names {
		s, ok := mcpCatalog[n]
		if !ok {
			known := make([]string, 0, len(mcpCatalog))
			for k := range mcpCatalog {
				known = append(known, k)
			}
			sort.Strings(known)
			return nil, fmt.Errorf("harness: unknown MCP server %q (known: %v)", n, known)
		}
		out[n] = s
	}
	return out, nil
}

// MCPConfig renders the servers as an mcp.json document: {"mcpServers": {...}}.
func MCPConfig(names []string) ([]byte, error) {
	servers, err := MCPServers(names)
	if err != nil {
		return nil, err
	}
	return mustJSON(map[string]any{"mcpServers": servers}), nil
}
