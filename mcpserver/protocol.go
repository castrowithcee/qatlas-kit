package mcpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

const (
	// currentVersion is served per request, with the version in params._meta and without a handshake.
	currentVersion = "2026-07-28"
	cacheTTLMillis = 60 * 60 * 1000

	metaVersionKey      = "io.modelcontextprotocol/protocolVersion"
	metaCapabilitiesKey = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfoKey   = "io.modelcontextprotocol/serverInfo"

	// maxEchoedVersionBytes bounds the client's version string repeated in an unsupported-version error.
	maxEchoedVersionBytes = 64

	codeParseError         = -32700
	codeInvalidRequest     = -32600
	codeMethodNotFound     = -32601
	codeInvalidParams      = -32602
	codeInternalError      = -32603
	codeUnsupportedVersion = -32022
)

// legacyVersions are the versions an initialize request negotiates, newest first.
var legacyVersions = []string{"2025-11-25", "2025-06-18"}

// versionHint names every way to reach the server, for a client that can only show an error text.
var versionHint = "this server speaks MCP " + currentVersion + " with per-request params._meta, or MCP " +
	strings.Join(legacyVersions, " or ") + " after an initialize request"

type message struct {
	ID     json.RawMessage
	Method string
	Params json.RawMessage
	// Ignored marks a client's answer to a request, which this server never sends.
	Ignored bool
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func resultResponse(id json.RawMessage, result any) response {
	return response{JSONRPC: "2.0", ID: id, Result: result}
}

func errorResponse(id json.RawMessage, code int, text string, data any) response {
	if len(id) == 0 {
		id = json.RawMessage(`null`)
	}
	return response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: text, Data: data}}
}

// decodeMessage reads one line. A non-zero code means the line is refused with that code and text; the
// returned message then carries the ID where one could be read.
func decodeMessage(line []byte) (message, int, string) {
	var fields map[string]json.RawMessage
	if len(bytes.TrimSpace(line)) == 0 || json.Unmarshal(line, &fields) != nil || fields == nil {
		return message{}, codeParseError, "Parse error: invalid JSON"
	}
	var rpcVersion, method string
	versionOK := json.Unmarshal(fields["jsonrpc"], &rpcVersion) == nil && rpcVersion == "2.0"
	if _, hasMethod := fields["method"]; versionOK && !hasMethod {
		_, hasResult := fields["result"]
		_, hasError := fields["error"]
		if hasResult != hasError && len(validID(fields["id"])) > 0 {
			return message{Ignored: true}, 0, ""
		}
	}
	if !versionOK || json.Unmarshal(fields["method"], &method) != nil || method == "" {
		return message{ID: validID(fields["id"])}, codeInvalidRequest, "Invalid Request"
	}
	id := fields["id"]
	if len(id) > 0 && len(validID(id)) == 0 {
		return message{}, codeInvalidRequest, "Invalid Request"
	}
	params := fields["params"]
	if len(params) == 0 {
		params = json.RawMessage(`{}`)
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(params, &object) != nil || object == nil {
		return message{ID: id, Method: method}, codeInvalidParams, "params must be an object"
	}
	return message{ID: id, Method: method, Params: params}, 0, ""
}

// validID returns raw when it is a JSON string or number, else nil. null and structured IDs are not IDs.
func validID(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return raw
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var number json.Number
	if decoder.Decode(&number) == nil {
		return raw
	}
	return nil
}

func (s *Server) serverMeta() map[string]any {
	return map[string]any{metaServerInfoKey: map[string]string{"name": s.cfg.Name, "version": s.cfg.Version}}
}

// declaresVersion reports whether params._meta names a protocol version.
func declaresVersion(raw json.RawMessage) bool {
	var params struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	_ = json.Unmarshal(raw, &params)
	_, ok := params.Meta[metaVersionKey]
	return ok
}

// requestVersion reads the version a 2026-07-28 request declares in params._meta.
func requestVersion(raw json.RawMessage) (string, error) {
	var params map[string]json.RawMessage
	if json.Unmarshal(raw, &params) != nil {
		return "", errors.New("params must be an object")
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal(params["_meta"], &meta) != nil || meta == nil {
		return "", errors.New(`params._meta must be an object declaring "` + metaVersionKey + `" and "` +
			metaCapabilitiesKey + `"; ` + versionHint)
	}
	var version string
	if json.Unmarshal(meta[metaVersionKey], &version) != nil || version == "" {
		return "", errors.New(`params._meta["` + metaVersionKey + `"] must be a non-empty string; ` + versionHint)
	}
	var capabilities map[string]json.RawMessage
	if json.Unmarshal(meta[metaCapabilitiesKey], &capabilities) != nil || capabilities == nil {
		return "", errors.New(`params._meta["` + metaCapabilitiesKey + `"] must be an object`)
	}
	return version, nil
}

// onlyParams refuses a params member outside allowed. It names the member, which is a key and not a value,
// bounded by the size of the message.
func onlyParams(raw json.RawMessage, allowed ...string) error {
	var params map[string]json.RawMessage
	if json.Unmarshal(raw, &params) != nil {
		return errors.New("params must be an object")
	}
	for name := range params {
		ok := false
		for _, a := range allowed {
			ok = ok || name == a
		}
		if !ok {
			return errors.New("unknown parameter")
		}
	}
	return nil
}

func echoVersion(version string) string {
	if len(version) > maxEchoedVersionBytes {
		return version[:maxEchoedVersionBytes]
	}
	return version
}

func unsupportedVersion(id json.RawMessage, requested string, supported []string) response {
	return errorResponse(id, codeUnsupportedVersion, "Unsupported protocol version", map[string]any{
		"supported": supported, "requested": strings.ToValidUTF8(echoVersion(requested), "")})
}
