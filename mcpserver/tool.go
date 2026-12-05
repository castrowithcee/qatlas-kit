package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/castrowithcee/qatlas-kit/jsonschema"
)

// Tool is one function the server offers a client.
type Tool struct {
	// Name identifies the tool in tools/call: 1 to 128 characters of letters, digits, '_', '-' and '.'.
	Name string
	// Description tells the client what the tool does.
	Description string
	// InputSchema is a jsonschema schema whose root has "type":"object". Every call is checked against it
	// before Call runs.
	InputSchema json.RawMessage
	// Annotations are the hints sent in tools/list.
	Annotations Annotations
	// Call runs the tool with arguments that satisfy InputSchema, always a JSON object. Its result is
	// encoded as JSON text. A *ToolError sets the code and message of a failure; any other error becomes the
	// code CodeRuntime with the error text. The context ends when the client cancels the call, when the
	// call timeout passes or when the server stops.
	Call func(ctx context.Context, arguments json.RawMessage) (any, error)
}

// Annotations are the MCP tool annotations. Each field states a property positively except where the
// zero value must be the pessimistic reading, so a tool that sets nothing is announced as one that may
// change and destroy data, is not idempotent and reaches an open world, which is the MCP default.
type Annotations struct {
	// ReadOnly: the tool does not change its environment. It implies a destructiveHint of false.
	ReadOnly bool
	// NonDestructive: a tool that changes its environment only adds or updates and never destroys.
	NonDestructive bool
	// Idempotent: calling the tool again with the same arguments has no further effect.
	Idempotent bool
	// ClosedWorld: the tool reaches only a closed set of things, not an open world such as the web.
	ClosedWorld bool
}

// Fixed error codes of tool failures the server itself produces. A *ToolError may carry any other code.
const (
	CodeInvalidArguments = "invalid-arguments"
	CodeRuntime          = "runtime"
	CodeTimeout          = "timeout"
)

// ToolError is a failure of a tool call with a code a caller can branch on.
type ToolError struct {
	Code    string
	Message string
}

func (e *ToolError) Error() string { return e.Code + ": " + e.Message }

var toolNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// checkTools validates every tool at start, so a mistake in a tool never waits for the first call.
func checkTools(tools []Tool) error {
	seen := make(map[string]bool, len(tools))
	for i, tool := range tools {
		switch {
		case !toolNamePattern.MatchString(tool.Name):
			return fmt.Errorf("mcpserver: tool %d has an invalid name", i)
		case seen[tool.Name]:
			return fmt.Errorf("mcpserver: tool name %q is used twice", tool.Name)
		case tool.Call == nil:
			return fmt.Errorf("mcpserver: tool %q has no Call", tool.Name)
		}
		seen[tool.Name] = true
		if err := jsonschema.CheckSchema(tool.InputSchema); err != nil {
			return fmt.Errorf("mcpserver: tool %q has an invalid input schema: %w", tool.Name, err)
		}
		var root struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(tool.InputSchema, &root) != nil || root.Type != "object" {
			return fmt.Errorf("mcpserver: the input schema of tool %q must have type object", tool.Name)
		}
	}
	return nil
}

func (a Annotations) wire() map[string]bool {
	return map[string]bool{
		"readOnlyHint":    a.ReadOnly,
		"destructiveHint": !a.ReadOnly && !a.NonDestructive,
		"idempotentHint":  a.Idempotent,
		"openWorldHint":   !a.ClosedWorld,
	}
}

// asToolError maps any error of a call to a tool error.
func asToolError(err error) *ToolError {
	var toolErr *ToolError
	if errors.As(err, &toolErr) {
		return toolErr
	}
	return &ToolError{Code: CodeRuntime, Message: err.Error()}
}
