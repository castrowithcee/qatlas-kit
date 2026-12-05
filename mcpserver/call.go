package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/castrowithcee/qatlas-kit/jsonschema"
)

// startCall checks a tools/call request and runs the tool in its own goroutine. Everything that needs no
// tool is answered here, before a slot is taken, so a rejected call never runs a function.
func (s *session) startCall(parent context.Context, msg message) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Meta      json.RawMessage `json:"_meta"`
	}
	decoder := json.NewDecoder(bytes.NewReader(msg.Params))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&params) != nil || params.Name == "" {
		s.write(errorResponse(msg.ID, codeInvalidParams, "invalid tool call parameters", nil))
		return
	}
	tool, ok := s.tools[params.Name]
	if !ok {
		s.write(errorResponse(msg.ID, codeInvalidParams, "unknown tool", nil))
		return
	}
	if len(params.Arguments) == 0 {
		params.Arguments = json.RawMessage(`{}`)
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(params.Arguments, &object) != nil || object == nil {
		s.write(errorResponse(msg.ID, codeInvalidParams, "tool arguments must be an object", nil))
		return
	}
	if err := jsonschema.ValidateJSON(tool.InputSchema, params.Arguments); err != nil {
		// The error names a path in the schema's words and never the rejected value.
		s.write(resultResponse(msg.ID, s.toolResult(nil, &ToolError{Code: CodeInvalidArguments, Message: err.Error()})))
		return
	}

	key := string(bytes.TrimSpace(msg.ID))
	ctx, cancel := context.WithTimeout(parent, s.cfg.CallTimeout)
	p := &pending{cancel: cancel}
	s.mu.Lock()
	switch {
	case s.pending[key] != nil:
		s.mu.Unlock()
		cancel()
		s.write(errorResponse(msg.ID, codeInvalidRequest, "request ID is already in progress", nil))
		return
	case len(s.pending) >= s.cfg.MaxInFlight:
		s.mu.Unlock()
		cancel()
		s.write(errorResponse(msg.ID, codeInternalError, "too many in-flight requests", nil))
		return
	}
	s.pending[key] = p
	s.wg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.wg.Done()
		defer cancel()
		result, err := s.run(ctx, tool, params.Arguments)
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = &ToolError{Code: CodeTimeout, Message: fmt.Sprintf("tool call exceeded %s", s.cfg.CallTimeout)}
		}
		response := resultResponse(msg.ID, s.toolResult(result, err))
		s.mu.Lock()
		defer s.mu.Unlock()
		if !p.cancelled {
			s.write(response)
		}
		delete(s.pending, key)
	}()
}

// run calls the tool and turns a panic into an error. The panic value is not reported: it may hold
// arguments.
func (s *session) run(ctx context.Context, tool Tool, arguments json.RawMessage) (result any, err error) {
	defer func() {
		if recover() != nil {
			fmt.Fprintf(s.cfg.Diagnostics, "tool %s panicked\n%s", tool.Name, debug.Stack())
			result, err = nil, &ToolError{Code: CodeRuntime, Message: "tool failed unexpectedly"}
		}
	}()
	return tool.Call(ctx, arguments)
}

// toolResult builds the result of a call; every text passes through the redactor.
func (s *session) toolResult(data any, err error) map[string]any {
	result := map[string]any{"resultType": "complete", "_meta": s.serverMeta()}
	if err == nil {
		encoded, marshalErr := json.Marshal(data)
		if marshalErr == nil {
			result["content"] = []map[string]string{{"type": "text", "text": s.cfg.Redactor.Apply(string(encoded))}}
			result["isError"] = false
			return result
		}
		err = &ToolError{Code: CodeRuntime, Message: "encode tool result"}
	}
	toolErr := asToolError(err)
	code, message := s.cfg.Redactor.Apply(toolErr.Code), s.cfg.Redactor.Apply(toolErr.Message)
	result["content"] = []map[string]string{{"type": "text", "text": code + ": " + message}}
	result["structuredContent"] = map[string]string{"code": code, "message": message}
	result["isError"] = true
	return result
}
