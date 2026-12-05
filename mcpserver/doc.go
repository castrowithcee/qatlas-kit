// Package mcpserver serves tools to a local agent over the Model Context Protocol (MCP) on a byte stream,
// normally a process's standard input and output, without a network port or a third-party library.
//
// An application passes a Config with the name and version of the server, its instructions and its tools
// to New and runs Serve on the streams. A Tool has a name, a description, an input schema, Annotations and
// a function. The function receives a context and arguments already checked against the schema and
// returns a result, which is encoded as JSON text, or an error.
//
// The server speaks MCP 2026-07-28, where every request declares its version and client capabilities in
// params._meta and needs no handshake, and MCP 2025-11-25 and 2025-06-18, which an initialize request
// negotiates once for the stream. It answers ping, server/discover, tools/list and tools/call, takes
// notifications/initialized and notifications/cancelled, and answers every other method with -32601.
// Messages are JSON-RPC 2.0, one per line. Resources, prompts, sampling and notifications to the client are
// not offered.
//
// # Always enforced
//
// Everything the client sends is untrusted. A message longer than the maximum size is discarded in fixed
// memory and answered with an error carrying its ID, when it has a top-level string or number ID of at
// most 256 bytes, and with a parse error and a null ID otherwise; the next line is read again. A message
// that is not valid JSON-RPC, or whose params are not an object, is refused with its error code.
//
// New checks every tool: a valid, unique name, a function, and an input schema that jsonschema accepts and
// whose root has "type":"object". A mistake makes New fail, so the server never starts with it.
//
// A tools/call request for an unknown tool is answered with -32602 and the fixed text "unknown tool". Its
// arguments, absent meaning an empty object, are checked against the schema of the tool before the
// function runs. Arguments that do not satisfy it end in a failed result with the code invalid-arguments
// and the jsonschema message, which names a path and never the rejected value; the function does not run.
// No error text repeats an argument value or a tool name. Client strings appear only as the member keys of
// such a path and as the requested version of an unsupported version error, cut to 64 bytes.
//
// A failed call is a result with isError true. Its text is "<code>: <message>" and its structuredContent
// holds code and message. A *ToolError sets both, any other error of the function becomes the code
// runtime, a call that outlives its timeout becomes the code timeout, and a panic becomes the code
// runtime with a fixed message. Every text of a result and of a diagnostic passes through the Redactor.
// Applications put no secret into a tool name, description or schema, which are sent as given.
//
// notifications/cancelled with the ID of a running call cancels its context and suppresses its response.
// At most Config.MaxInFlight calls run at once. A further call is rejected at once with -32603 and the text
// "too many in-flight requests", without running its function and without waiting, because waiting would
// stop the server reading the cancellations that free a slot. A call that reuses the ID of a running one is
// rejected with -32600.
//
// Serve writes only protocol messages to its output. Diagnostics go to Config.Diagnostics, which the
// application must not point at that output. When the output fails, Serve cancels the running calls and
// returns the error. When the input ends, it waits for the running calls, so a client that sends its
// requests and closes the input still receives every response.
//
// # Options
//
//   - Config.Instructions: the text of the instructions member. Default: empty.
//   - Config.Redactor: the secrets to remove from results, errors and diagnostics. Default: no secrets.
//   - Config.Diagnostics: where diagnostic lines go. Default: nowhere.
//   - Config.MaxMessageBytes: the longest accepted message. Default: 1 MiB.
//   - Config.MaxInFlight: the number of calls running at once. Default: 16.
//   - Config.CallTimeout: the time after which a call's context ends. Default: 2 minutes.
//   - Annotations: the four hints of tools/list. The zero value announces a tool that may destroy data, is
//     not idempotent and reaches an open world, the MCP defaults; ReadOnly, NonDestructive, Idempotent and
//     ClosedWorld each narrow one hint, and ReadOnly also announces destructiveHint false.
package mcpserver
