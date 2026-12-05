package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/redact"
)

const testMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

const echoSchema = `{"type":"object","properties":{"text":{"type":"string","maxLength":8},"count":{"type":"integer"}},"required":["text"],"additionalProperties":false}`

type reply struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

type toolResultJSON struct {
	Content []struct {
		Type, Text string
	} `json:"content"`
	StructuredContent map[string]string `json:"structuredContent"`
	IsError           bool              `json:"isError"`
}

func (r reply) tool(t *testing.T) toolResultJSON {
	t.Helper()
	var result toolResultJSON
	if r.Error != nil || json.Unmarshal(r.Result, &result) != nil {
		t.Fatalf("not a tool result: %+v", r)
	}
	return result
}

func newServer(t *testing.T, cfg Config) *Server {
	t.Helper()
	if cfg.Name == "" {
		cfg.Name, cfg.Version = "testsrv", "1.2.3"
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// run serves input to its end and returns the replies by raw ID, in order, and the raw output.
func run(t *testing.T, s *Server, input string) (map[string]reply, string) {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	return decodeOutput(t, out.String()), out.String()
}

func decodeOutput(t *testing.T, text string) map[string]reply {
	t.Helper()
	replies := map[string]reply{}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if line == "" {
			continue
		}
		var r reply
		var envelope struct {
			JSONRPC string `json:"jsonrpc"`
		}
		if json.Unmarshal([]byte(line), &r) != nil || json.Unmarshal([]byte(line), &envelope) != nil || envelope.JSONRPC != "2.0" {
			t.Fatalf("stdout line is not a JSON-RPC message: %q", line)
		}
		replies[string(r.ID)] = r
	}
	return replies
}

func echoTool(calls *atomic.Int32) Tool {
	return Tool{
		Name: "echo", Description: "Echo the text.", InputSchema: json.RawMessage(echoSchema),
		Annotations: Annotations{ReadOnly: true, Idempotent: true, ClosedWorld: true},
		Call: func(_ context.Context, args json.RawMessage) (any, error) {
			calls.Add(1)
			var a struct{ Text string }
			_ = json.Unmarshal(args, &a)
			return map[string]string{"echo": a.Text}, nil
		},
	}
}

func call(id any, name, args string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%v,"method":"tools/call","params":{%s,"name":%q,"arguments":%s}}`+"\n",
		id, testMeta, name, args)
}

func TestInitializeNegotiatesLegacyVersions(t *testing.T) {
	s := newServer(t, Config{Instructions: "use echo"})
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{}}}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}` + "\n" +
		`{"jsonrpc":"2.0","id":4,"method":"initialize","params":{}}` + "\n"
	got, _ := run(t, s, input)
	for id, want := range map[string]string{"1": "2025-11-25", "2": "2025-06-18"} {
		var result struct {
			ProtocolVersion string
			Instructions    string
			ServerInfo      map[string]string
		}
		if err := json.Unmarshal(got[id].Result, &result); err != nil || result.ProtocolVersion != want ||
			result.Instructions != "use echo" || result.ServerInfo["name"] != "testsrv" {
			t.Fatalf("initialize %s = %s", id, got[id].Result)
		}
	}
	unknown := got["3"].Error
	if unknown == nil || unknown.Code != codeUnsupportedVersion {
		t.Fatalf("unknown version = %+v", got["3"])
	}
	data, _ := json.Marshal(unknown.Data)
	if string(data) != `{"requested":"1999-01-01","supported":["2025-11-25","2025-06-18"]}` {
		t.Fatalf("data = %s", data)
	}
	if got["4"].Error == nil || got["4"].Error.Code != codeInvalidParams {
		t.Fatalf("missing version = %+v", got["4"])
	}
}

func TestLegacySessionServesRequestsWithoutMeta(t *testing.T) {
	var calls atomic.Int32
	s := newServer(t, Config{Tools: []Tool{echoTool(&calls)}})
	input := `{"jsonrpc":"2.0","id":0,"method":"ping"}` + "\n" + // before initialize: refused
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}` + "\n" +
		`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}` + "\n"
	got, _ := run(t, s, input)
	if got["0"].Error == nil || got["0"].Error.Code != codeInvalidParams {
		t.Fatalf("ping before initialize = %+v", got["0"])
	}
	if got["2"].Error != nil || got["3"].tool(t).IsError || calls.Load() != 1 {
		t.Fatalf("session requests failed: %+v %+v", got["2"], got["3"])
	}
}

func TestPerRequestVersionNeedsNoInitialize(t *testing.T) {
	s := newServer(t, Config{Instructions: "read me"})
	input := `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + testMeta + `}}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"ping","params":{` + testMeta + `}}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"ping","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2030-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}` + "\n" +
		`{"jsonrpc":"2.0","id":4,"method":"ping","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}` + "\n" +
		`{"jsonrpc":"2.0","id":5,"method":"resources/list","params":{` + testMeta + `}}` + "\n"
	got, _ := run(t, s, input)
	var discover struct {
		Instructions      string
		SupportedVersions []string
	}
	if err := json.Unmarshal(got["1"].Result, &discover); err != nil || discover.Instructions != "read me" ||
		len(discover.SupportedVersions) != 1 || discover.SupportedVersions[0] != "2026-07-28" {
		t.Fatalf("discover = %s", got["1"].Result)
	}
	if got["2"].Error != nil {
		t.Fatalf("ping = %+v", got["2"])
	}
	if e := got["3"].Error; e == nil || e.Code != codeUnsupportedVersion {
		t.Fatalf("unsupported = %+v", got["3"])
	}
	if e := got["4"].Error; e == nil || e.Code != codeInvalidParams {
		t.Fatalf("missing capabilities = %+v", got["4"])
	}
	if e := got["5"].Error; e == nil || e.Code != codeMethodNotFound {
		t.Fatalf("unknown method = %+v", got["5"])
	}
}

func TestToolsListKeepsOrderSchemaAndAnnotations(t *testing.T) {
	var calls atomic.Int32
	plain := Tool{Name: "plain", Description: "d", InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(context.Context, json.RawMessage) (any, error) { return nil, nil }}
	s := newServer(t, Config{Tools: []Tool{plain, echoTool(&calls)}})
	got, _ := run(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{`+testMeta+`}}`+"\n")
	var result struct {
		Tools []struct {
			Name, Description string
			InputSchema       json.RawMessage
			Annotations       map[string]bool
		}
	}
	if err := json.Unmarshal(got["1"].Result, &result); err != nil || len(result.Tools) != 2 {
		t.Fatalf("list = %s", got["1"].Result)
	}
	first, second := result.Tools[0], result.Tools[1]
	if first.Name != "plain" || second.Name != "echo" || second.Description != "Echo the text." ||
		!bytes.Equal(second.InputSchema, []byte(echoSchema)) {
		t.Fatalf("list = %s", got["1"].Result)
	}
	wantPlain := map[string]bool{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": false, "openWorldHint": true}
	wantEcho := map[string]bool{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
	for name, pair := range map[string][2]map[string]bool{"plain": {first.Annotations, wantPlain}, "echo": {second.Annotations, wantEcho}} {
		if fmt.Sprint(pair[0]) != fmt.Sprint(pair[1]) {
			t.Fatalf("%s annotations = %v, want %v", name, pair[0], pair[1])
		}
	}
}

func TestNonDestructiveAnnotation(t *testing.T) {
	if got := (Annotations{NonDestructive: true}).wire(); got["destructiveHint"] {
		t.Fatalf("wire = %v", got)
	}
}

func TestToolsCallRunsFunctionWithValidArguments(t *testing.T) {
	var calls atomic.Int32
	s := newServer(t, Config{Tools: []Tool{echoTool(&calls)}})
	got, _ := run(t, s, call(1, "echo", `{"text":"hello"}`)+call(2, "echo", `{"text":"x","count":3}`))
	r := got["1"].tool(t)
	if r.IsError || len(r.Content) != 1 || r.Content[0].Type != "text" || r.Content[0].Text != `{"echo":"hello"}` {
		t.Fatalf("result = %+v", r)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestToolsCallRejectsInvalidArgumentsWithoutRunningAndWithoutTheValue(t *testing.T) {
	var calls atomic.Int32
	s := newServer(t, Config{Tools: []Tool{echoTool(&calls)}})
	const leak = "SENTINEL-VALUE-123"
	deep := strings.Repeat("[", 20000) + strings.Repeat("]", 20000)
	input := call(1, "echo", `{"text":"`+leak+`"}`) + // over maxLength
		call(2, "echo", `{"text":"ok","count":"`+leak+`"}`) + // wrong type
		call(3, "echo", `{"count":1}`) + // missing required
		call(4, "echo", `{"text":"ok","extra":"`+leak+`"}`) + // value of unknown member
		call(5, "echo", `["`+leak+`"]`) + // not an object
		call(6, "echo", `{"text":`+deep+`}`) // deeper than the JSON decoder allows, so it is refused
	got, raw := run(t, s, input)
	if calls.Load() != 0 {
		t.Fatalf("function ran %d times", calls.Load())
	}
	if strings.Contains(raw, leak) {
		t.Fatalf("output repeats a value: %s", raw)
	}
	for _, id := range []string{"1", "2", "3", "4"} {
		r := got[id].tool(t)
		if !r.IsError || r.StructuredContent["code"] != CodeInvalidArguments || r.StructuredContent["message"] == "" ||
			r.Content[0].Text != CodeInvalidArguments+": "+r.StructuredContent["message"] {
			t.Fatalf("id %s = %+v", id, r)
		}
	}
	if e := got["5"].Error; e == nil || e.Code != codeInvalidParams {
		t.Fatalf("id 5 = %+v", got["5"])
	}
	// The JSON decoder's depth limit refuses the whole message before any ID is read.
	if e := got["null"].Error; e == nil || e.Code != codeParseError {
		t.Fatalf("deep message = %+v", got["null"])
	}
}

func TestToolsCallUnknownToolAndMalformedParams(t *testing.T) {
	var calls atomic.Int32
	s := newServer(t, Config{Tools: []Tool{echoTool(&calls)}})
	input := call(1, "SENTINEL-TOOL", `{}`) +
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{` + testMeta + `}}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{` + testMeta + `,"name":"echo","arguments":{"text":"a"},"other":1}}` + "\n"
	got, raw := run(t, s, input)
	if e := got["1"].Error; e == nil || e.Code != codeInvalidParams || e.Message != "unknown tool" {
		t.Fatalf("unknown tool = %+v", got["1"])
	}
	if strings.Contains(raw, "SENTINEL-TOOL") {
		t.Fatalf("output repeats the tool name: %s", raw)
	}
	for _, id := range []string{"2", "3"} {
		if e := got[id].Error; e == nil || e.Code != codeInvalidParams {
			t.Fatalf("id %s = %+v", id, got[id])
		}
	}
	if calls.Load() != 0 {
		t.Fatal("function ran")
	}
}

func TestNewRefusesInvalidConfig(t *testing.T) {
	ok := func() Tool {
		return Tool{Name: "a", InputSchema: json.RawMessage(`{"type":"object"}`),
			Call: func(context.Context, json.RawMessage) (any, error) { return nil, nil }}
	}
	with := func(edit func(*Tool)) Config {
		tool := ok()
		edit(&tool)
		return Config{Name: "n", Version: "1", Tools: []Tool{tool}}
	}
	tests := map[string]Config{
		"no name":            {Version: "1"},
		"no version":         {Name: "n"},
		"negative size":      {Name: "n", Version: "1", MaxMessageBytes: -1},
		"negative in flight": {Name: "n", Version: "1", MaxInFlight: -1},
		"negative timeout":   {Name: "n", Version: "1", CallTimeout: -1},
		"empty tool name":    with(func(t *Tool) { t.Name = "" }),
		"bad tool name":      with(func(t *Tool) { t.Name = "a b" }),
		"no function":        with(func(t *Tool) { t.Call = nil }),
		"no schema":          with(func(t *Tool) { t.InputSchema = nil }),
		"invalid schema":     with(func(t *Tool) { t.InputSchema = json.RawMessage(`{"type":"object","oneOf":[]}`) }),
		"malformed keyword":  with(func(t *Tool) { t.InputSchema = json.RawMessage(`{"type":"object","minProperties":"x"}`) }),
		"root not object":    with(func(t *Tool) { t.InputSchema = json.RawMessage(`{"type":"string"}`) }),
		"duplicate":          {Name: "n", Version: "1", Tools: []Tool{ok(), ok()}},
	}
	for name, cfg := range tests {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: New accepted the config", name)
		}
	}
	if _, err := New(Config{Name: "n", Version: "1", Tools: []Tool{ok()}}); err != nil {
		t.Fatal(err)
	}
}

func TestFailuresCarryCodeAndMessageAndNoSecret(t *testing.T) {
	const secret = "s3cr3t-token-value"
	redactor := &redact.Redactor{}
	redactor.Add(secret)
	schema := json.RawMessage(`{"type":"object"}`)
	tools := []Tool{
		{Name: "coded", InputSchema: schema, Call: func(context.Context, json.RawMessage) (any, error) {
			return nil, &ToolError{Code: "not-found", Message: "no such thing " + secret}
		}},
		{Name: "plain", InputSchema: schema, Call: func(context.Context, json.RawMessage) (any, error) {
			return nil, fmt.Errorf("wrapped: %w", errors.New("boom "+secret))
		}},
		{Name: "leaky", InputSchema: schema, Call: func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"token": secret, "other": "a\"" + secret}, nil
		}},
	}
	s := newServer(t, Config{Tools: tools, Redactor: redactor})
	got, raw := run(t, s, call(1, "coded", `{}`)+call(2, "plain", `{}`)+call(3, "leaky", `{}`))
	if strings.Contains(raw, secret) {
		t.Fatalf("output holds the secret: %s", raw)
	}
	coded := got["1"].tool(t)
	if !coded.IsError || coded.StructuredContent["code"] != "not-found" ||
		coded.StructuredContent["message"] != "no such thing "+redact.Marker ||
		coded.Content[0].Text != "not-found: no such thing "+redact.Marker {
		t.Fatalf("coded = %+v", coded)
	}
	plain := got["2"].tool(t)
	if !plain.IsError || plain.StructuredContent["code"] != CodeRuntime ||
		plain.StructuredContent["message"] != "wrapped: boom "+redact.Marker {
		t.Fatalf("plain = %+v", plain)
	}
	if leaky := got["3"].tool(t); leaky.IsError || !strings.Contains(leaky.Content[0].Text, redact.Marker) {
		t.Fatalf("leaky = %+v", leaky)
	}
}

func TestPanicBecomesFixedErrorAndDiagnosticsStayApart(t *testing.T) {
	const secret = "panic-secret-value"
	redactor := &redact.Redactor{}
	redactor.Add(secret)
	tool := Tool{Name: "boom", InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(context.Context, json.RawMessage) (any, error) { panic(secret) }}
	var diag bytes.Buffer
	s := newServer(t, Config{Tools: []Tool{tool}, Redactor: redactor, Diagnostics: &diag})
	got, raw := run(t, s, call(1, "boom", `{}`))
	r := got["1"].tool(t)
	if !r.IsError || r.StructuredContent["code"] != CodeRuntime || strings.Contains(raw, secret) {
		t.Fatalf("result = %s", raw)
	}
	if !strings.Contains(diag.String(), "tool boom panicked") || strings.Contains(diag.String(), secret) {
		t.Fatalf("diagnostics = %q", diag.String())
	}
}

// blocker is a tool that signals its start and waits for its context or a release.
type blocker struct {
	started  chan string
	release  chan struct{}
	canceled chan error
	calls    atomic.Int32
}

func newBlocker() *blocker {
	return &blocker{started: make(chan string, 64), release: make(chan struct{}), canceled: make(chan error, 64)}
}

func (b *blocker) tool() Tool {
	return Tool{Name: "block", InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(ctx context.Context, _ json.RawMessage) (any, error) {
			b.calls.Add(1)
			b.started <- "start"
			select {
			case <-ctx.Done():
				b.canceled <- ctx.Err()
				return nil, ctx.Err()
			case <-b.release:
				return "done", nil
			}
		}}
}

// pipes runs Serve on pipes so a test sends and reads lines while calls run.
type pipes struct {
	in   *io.PipeWriter
	out  *lineReader
	done chan error
}

type lineReader struct {
	r  *io.PipeReader
	ch chan string
}

func startPipes(t *testing.T, s *Server) *pipes {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	p := &pipes{in: inW, out: &lineReader{r: outR, ch: make(chan string, 64)}, done: make(chan error, 1)}
	go func() {
		p.done <- s.Serve(context.Background(), inR, outW)
		outW.Close()
	}()
	go func() {
		var buf bytes.Buffer
		chunk := make([]byte, 4096)
		for {
			n, err := outR.Read(chunk)
			buf.Write(chunk[:n])
			for {
				i := bytes.IndexByte(buf.Bytes(), '\n')
				if i < 0 {
					break
				}
				p.out.ch <- string(buf.Next(i + 1))
			}
			if err != nil {
				close(p.out.ch)
				return
			}
		}
	}()
	t.Cleanup(func() { inW.Close() })
	return p
}

func (p *pipes) send(t *testing.T, line string) {
	t.Helper()
	if _, err := io.WriteString(p.in, line); err != nil {
		t.Fatal(err)
	}
}

func (p *pipes) next(t *testing.T) reply {
	t.Helper()
	select {
	case line, ok := <-p.out.ch:
		if !ok {
			t.Fatal("output closed")
		}
		return decodeOutput(t, line)[firstID(line)]
	case <-time.After(5 * time.Second):
		t.Fatal("no output")
	}
	return reply{}
}

func firstID(line string) string {
	var r reply
	_ = json.Unmarshal([]byte(line), &r)
	return string(r.ID)
}

func waitStarted(t *testing.T, b *blocker, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-b.started:
		case <-time.After(5 * time.Second):
			t.Fatal("call did not start")
		}
	}
}

func TestCancelledNotificationCancelsContextAndSuppressesResponse(t *testing.T) {
	b := newBlocker()
	s := newServer(t, Config{Tools: []Tool{b.tool()}})
	p := startPipes(t, s)
	p.send(t, call(`"req-1"`, "block", `{}`))
	waitStarted(t, b, 1)
	p.send(t, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"req-1","reason":"x"}}`+"\n")
	select {
	case err := <-b.canceled:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("context error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("context not cancelled")
	}
	p.send(t, `{"jsonrpc":"2.0","id":2,"method":"ping","params":{`+testMeta+`}}`+"\n")
	// The ping reply is the first output: the cancelled call wrote nothing before it.
	if r := p.next(t); string(r.ID) != "2" {
		t.Fatalf("first output = %+v", r)
	}
	p.in.Close()
	if err := <-p.done; err != nil {
		t.Fatal(err)
	}
	if rest, ok := <-p.out.ch; ok {
		t.Fatalf("response of the cancelled call: %q", rest)
	}
}

func TestInFlightLimitRejectsWithoutRunningAndFreesSlot(t *testing.T) {
	b := newBlocker()
	s := newServer(t, Config{Tools: []Tool{b.tool()}, MaxInFlight: 2})
	p := startPipes(t, s)
	p.send(t, call(1, "block", `{}`))
	p.send(t, call(2, "block", `{}`))
	waitStarted(t, b, 2)
	p.send(t, call(3, "block", `{}`))
	r := p.next(t)
	if string(r.ID) != "3" || r.Error == nil || r.Error.Code != codeInternalError || r.Error.Message != "too many in-flight requests" {
		t.Fatalf("third call = %+v", r)
	}
	p.send(t, call(2, "block", `{}`)) // a running ID is rejected, too
	if r := p.next(t); r.Error == nil || r.Error.Code != codeInvalidRequest {
		t.Fatalf("duplicate = %+v", r)
	}
	if b.calls.Load() != 2 {
		t.Fatalf("function ran %d times", b.calls.Load())
	}
	close(b.release)
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		seen[string(p.next(t).ID)] = true
	}
	if !seen["1"] || !seen["2"] {
		t.Fatalf("responses = %v", seen)
	}
	p.send(t, call(4, "block", `{}`))
	if r := p.next(t); string(r.ID) != "4" || r.tool(t).IsError {
		t.Fatalf("call after the slots freed = %+v", r)
	}
}

func TestCallTimeoutEndsContext(t *testing.T) {
	b := newBlocker()
	s := newServer(t, Config{Tools: []Tool{b.tool()}, CallTimeout: 20 * time.Millisecond})
	got, _ := run(t, s, call(1, "block", `{}`))
	r := got["1"].tool(t)
	if !r.IsError || r.StructuredContent["code"] != CodeTimeout {
		t.Fatalf("result = %+v", r)
	}
}

func TestOversizedMessageAnswersWithIDAndNextMessageIsRead(t *testing.T) {
	const limit = 1024
	var calls atomic.Int32
	s := newServer(t, Config{Tools: []Tool{echoTool(&calls)}, MaxMessageBytes: limit})
	filler := strings.Repeat("x", 3*limit)
	valid := `{"jsonrpc":"2.0","id":2,"method":"ping","params":{` + testMeta + `}}`
	input := `{"jsonrpc":"2.0","method":"tools/call","params":{"id":99,"blob":"` + filler + `"},"id":"req-1"}` + "\n" +
		`{"params":{"id":5,"blob":"` + filler + `"}}` + "\n" +
		`{"id":42,"blob":"` + filler + `"}` + "\n" +
		valid + "\n" +
		`{"id":"eof","blob":"` + filler
	got, _ := run(t, s, input)
	for _, id := range []string{`"req-1"`, "42", `"eof"`} {
		r, ok := got[id]
		if !ok || r.Error == nil || r.Error.Code != codeInvalidRequest || !strings.Contains(r.Error.Message, "1024") {
			t.Fatalf("response %s = %+v", id, r)
		}
	}
	if r := got["null"]; r.Error == nil || r.Error.Code != codeParseError {
		t.Fatalf("nested-id response = %+v", r)
	}
	if got["2"].Error != nil || len(got["2"].Result) == 0 {
		t.Fatal("message after the oversized ones was not served")
	}
}

func TestMessageAtTheLimitIsServed(t *testing.T) {
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{` + testMeta + `}}`
	s := newServer(t, Config{MaxMessageBytes: len(ping)})
	got, _ := run(t, s, ping+"\n")
	if got["1"].Error != nil {
		t.Fatalf("ping = %+v", got["1"])
	}
}

func TestMalformedMessagesAndNotifications(t *testing.T) {
	s := newServer(t, Config{})
	input := "not json\n" +
		`{"jsonrpc":"1.0","id":1,"method":"ping"}` + "\n" +
		`{"jsonrpc":"2.0","id":{"a":1},"method":"ping"}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"ping","params":[]}` + "\n" +
		`{"jsonrpc":"2.0","method":"ping","params":[]}` + "\n" + // notification: no reply
		`{"jsonrpc":"2.0","method":"unknown/notification"}` + "\n" +
		`{"jsonrpc":"2.0","id":9,"result":{}}` + "\n" + // answer to nothing: no reply
		`{"jsonrpc":"2.0","id":4,"method":"ping","params":{` + testMeta + `}}` + "\n"
	got, raw := run(t, s, input)
	if n := strings.Count(raw, "\n"); n != 5 {
		t.Fatalf("%d responses: %s", n, raw)
	}
	for id, code := range map[string]int{"null": codeParseError, "1": codeInvalidRequest, "3": codeInvalidParams} {
		if e := got[id].Error; e == nil || (id != "null" && e.Code != code) {
			t.Fatalf("id %s = %+v", id, got[id])
		}
	}
	if got["4"].Error != nil {
		t.Fatalf("ping = %+v", got["4"])
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("pipe closed") }

func TestServeReturnsWriteError(t *testing.T) {
	s := newServer(t, Config{})
	err := s.Serve(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping","params":{`+testMeta+`}}`+"\n"), failWriter{})
	if err == nil || !strings.Contains(err.Error(), "pipe closed") {
		t.Fatalf("err = %v", err)
	}
}

func TestServeCancelsCallsWhenContextEnds(t *testing.T) {
	b := newBlocker()
	s := newServer(t, Config{Tools: []Tool{b.tool()}})
	inR, inW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, inR, &out) }()
	io.WriteString(inW, call(1, "block", `{}`))
	waitStarted(t, b, 1)
	cancel()
	select {
	case <-b.canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("call not cancelled")
	}
	inW.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentCallsAreRaceFree(t *testing.T) {
	var calls atomic.Int32
	var wg sync.WaitGroup
	s := newServer(t, Config{Tools: []Tool{echoTool(&calls)}, MaxInFlight: 1000})
	var input strings.Builder
	for i := 0; i < 200; i++ {
		input.WriteString(call(i, "echo", `{"text":"a"}`))
		if i%10 == 0 {
			input.WriteString(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":` + fmt.Sprint(i) + `}}` + "\n")
		}
	}
	wg.Add(1)
	go func() { defer wg.Done(); run(t, s, input.String()) }()
	wg.Wait()
}

func TestStdoutHoldsOnlyProtocol(t *testing.T) {
	var calls atomic.Int32
	var diag bytes.Buffer
	s := newServer(t, Config{Tools: []Tool{echoTool(&calls)}, Diagnostics: &diag})
	input := "garbage\n" + call(1, "echo", `{"text":"a"}`) + call(2, "nope", `{}`) +
		`{"jsonrpc":"2.0","id":3,"method":"x","params":{` + testMeta + `}}` + "\n"
	_, raw := run(t, s, input) // decodeOutput fails on any line that is not a JSON-RPC message
	if strings.Count(raw, "\n") != 4 || diag.Len() != 0 {
		t.Fatalf("raw = %q, diagnostics = %q", raw, diag.String())
	}
}
