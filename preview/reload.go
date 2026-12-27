package preview

import (
	"bytes"
	_ "embed"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"
)

//go:embed reload.js
var reloadScript string

// withScript appends the script that reloads a page. UTF-16 would turn it into other characters, so such a
// document stays as it is.
func withScript(data []byte) []byte {
	if bytes.IndexByte(data, 0) >= 0 || bytes.HasPrefix(data, []byte{0xff, 0xfe}) ||
		bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		return data
	}
	return append(data, "<script nonce=\""+newSecret()+"\">"+reloadScript+"</script>"...)
}

// shell answers with a page of the server that shows the file of the same address in a frame and reloads the
// frame. Only the file itself carries the sandbox, so the frame has no more rights than the file alone.
func (s *Server) shell(w http.ResponseWriter, r *http.Request, name string) {
	nonce := newSecret()
	page := "<!doctype html>\n<meta charset=\"utf-8\">\n<title>" + html.EscapeString(strings.ToValidUTF8(name, "?")) +
		"</title>\n<style>html,body{margin:0;height:100%}iframe{border:0;width:100%;height:100%;display:block}" +
		"</style>\n<iframe></iframe><script data-shell nonce=\"" + nonce + "\">" + reloadScript + "</script>\n"
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy",
		"script-src 'nonce-"+nonce+"'; base-uri 'none'; frame-ancestors 'self'")
	h.Set("Content-Length", strconv.Itoa(len(page)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, page)
	}
}
