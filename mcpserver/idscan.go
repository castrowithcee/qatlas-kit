package mcpserver

import "encoding/json"

// maxIDBytes bounds the raw request ID echoed back for an oversized message. maxKeyBytes only needs to hold
// the quoted key "id".
const (
	maxIDBytes  = 256
	maxKeyBytes = 8
)

const (
	scanStart = iota
	scanKey
	scanKeyString
	scanColon
	scanValue
	scanValueString
	scanValueScalar
	scanValueNested
	scanComma
	scanDone
)

// idScanner extracts the raw top-level "id" of a JSON object from a byte stream of any length, in any
// fragmentation, with fixed memory. A key written with escapes never matches "id". Only a string or number
// of at most maxIDBytes counts as an ID; the last "id" member wins, so any unusable one clears it.
type idScanner struct {
	mode     int
	inString bool
	escaped  bool
	nesting  int
	isID     bool
	buf      []byte
	overflow bool
	id       json.RawMessage
}

// ID returns the last valid string or number ID seen so far, or nil.
func (s *idScanner) ID() json.RawMessage { return s.id }

func (s *idScanner) feed(p []byte) {
	for _, c := range p {
		if s.mode == scanDone {
			return
		}
		s.step(c)
	}
}

func isJSONSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func (s *idScanner) begin(mode int, c byte) {
	s.mode = mode
	s.buf = append(s.buf[:0], c)
	s.overflow = false
	s.inString = false
	s.escaped = false
}

func (s *idScanner) capture(c byte) {
	limit := maxIDBytes
	if s.mode == scanKeyString {
		limit = maxKeyBytes
	}
	if len(s.buf) >= limit {
		s.overflow = true
		return
	}
	s.buf = append(s.buf, c)
}

// stringEnds consumes one byte of a string body and reports whether it was the closing quote.
func (s *idScanner) stringEnds(c byte) bool {
	switch {
	case s.escaped:
		s.escaped = false
	case c == '\\':
		s.escaped = true
	case c == '"':
		return true
	}
	return false
}

func (s *idScanner) step(c byte) {
	switch s.mode {
	case scanStart:
		if isJSONSpace(c) {
			return
		}
		if c == '{' {
			s.mode = scanKey
			return
		}
		s.mode = scanDone
	case scanKey:
		switch {
		case c == '"':
			s.begin(scanKeyString, c)
		case c == '}' || !isJSONSpace(c):
			s.mode = scanDone
		}
	case scanKeyString:
		s.capture(c)
		if s.stringEnds(c) {
			s.isID = !s.overflow && string(s.buf) == `"id"`
			s.mode = scanColon
		}
	case scanColon:
		if isJSONSpace(c) {
			return
		}
		if c != ':' {
			s.mode = scanDone
			return
		}
		s.mode = scanValue
	case scanValue:
		switch {
		case isJSONSpace(c):
		case c == '"':
			s.begin(scanValueString, c)
		case c == '{' || c == '[':
			s.mode = scanValueNested
			s.nesting = 1
			s.inString = false
			s.escaped = false
		case c == ',' || c == '}' || c == ']' || c == ':':
			s.mode = scanDone
		default:
			s.begin(scanValueScalar, c)
		}
	case scanValueString:
		s.capture(c)
		if s.stringEnds(c) {
			s.finishValue(true)
		}
	case scanValueScalar:
		if isJSONSpace(c) || c == ',' || c == '}' {
			s.finishValue(false)
			s.step(c)
			return
		}
		s.capture(c)
	case scanValueNested:
		s.stepNested(c)
	case scanComma:
		switch {
		case isJSONSpace(c):
		case c == ',':
			s.mode = scanKey
		default:
			s.mode = scanDone
		}
	}
}

func (s *idScanner) stepNested(c byte) {
	if s.inString {
		if s.stringEnds(c) {
			s.inString = false
		}
		return
	}
	switch c {
	case '"':
		s.inString = true
	case '{', '[':
		s.nesting++
	case '}', ']':
		s.nesting--
		if s.nesting == 0 {
			if s.isID {
				s.id = nil
			}
			s.mode = scanComma
		}
	}
}

func (s *idScanner) finishValue(isString bool) {
	s.mode = scanComma
	if !s.isID {
		return
	}
	s.id = nil
	if s.overflow || len(s.buf) == 0 {
		return
	}
	if !isString && s.buf[0] != '-' && (s.buf[0] < '0' || s.buf[0] > '9') {
		return
	}
	if json.Valid(s.buf) {
		s.id = append(json.RawMessage(nil), s.buf...)
	}
}
