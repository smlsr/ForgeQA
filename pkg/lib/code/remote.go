package code

import (
	"context"
	"encoding/json"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Remote is an optional external symbol service, for example Serena or
// CodeGraph reached over MCP. The local index stays the source of truth; a
// remote only adds references the parsers could not see (dynamic dispatch,
// generated code, cross-repository callers).
type Remote interface {
	// Name identifies the service in logs.
	Name() string
	// References lists the symbols that refer to symbol.
	References(ctx context.Context, symbol string) ([]common.CodeSymbol, error)
}

// ToolCaller calls one tool of an MCP server. The worker's MCP connector
// implements it; tests use a function.
type ToolCaller interface {
	CallTool(ctx context.Context, tool string, args map[string]any) (json.RawMessage, error)
}

// ToolCallerFunc adapts a function to [ToolCaller].
type ToolCallerFunc func(ctx context.Context, tool string, args map[string]any) (json.RawMessage, error)

// CallTool implements ToolCaller.
func (f ToolCallerFunc) CallTool(ctx context.Context, tool string, args map[string]any) (json.RawMessage, error) {
	return f(ctx, tool, args)
}

// MCPReferences is a [Remote] over a ToolCaller. The tool is called with
// {"symbol": name} and must answer a JSON array of {name, kind, file, line}
// objects; the Serena and CodeGraph servers are fronted by a connector that
// produces this shape.
type MCPReferences struct {
	// Service names the server in logs.
	Service string
	Caller  ToolCaller
	// Tool is the tool name, for example find_referencing_symbols.
	Tool string
}

// Name implements Remote.
func (m MCPReferences) Name() string { return m.Service }

// References implements Remote.
func (m MCPReferences) References(ctx context.Context, symbol string) ([]common.CodeSymbol, error) {
	raw, err := m.Caller.CallTool(ctx, m.Tool, map[string]any{"symbol": symbol})
	if err != nil {
		return nil, fmt.Errorf("code: %s %s: %w", m.Service, m.Tool, err)
	}
	var out []common.CodeSymbol
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("code: %s %s answered %w", m.Service, m.Tool, err)
	}
	return out, nil
}
