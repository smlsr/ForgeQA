package log

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

type redactingWriter struct {
	mu sync.Mutex
	w  io.Writer
}

// NewRedactingWriter returns a writer that redacts each JSON log line before
// passing it to w. Every top-level field value goes through redact.Any, and a
// sensitive key (authorization, password, secret, token, api_key, value) is
// masked. An authorization value keeps its scheme, so "Bearer abc" becomes
// "Bearer ***". Field order is preserved. A write that is not a JSON object is
// passed through redact.String. Write reports len(p) on success.
func NewRedactingWriter(w io.Writer) io.Writer { return &redactingWriter{w: w} }

func (r *redactingWriter) Write(p []byte) (int, error) {
	out := redactLine(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

func redactLine(p []byte) []byte {
	body := bytes.TrimRight(p, "\r\n")
	trailer := p[len(body):]
	out, ok := redactObject(body)
	if !ok {
		out = []byte(redact.String(string(body)))
	}
	return append(out, trailer...)
}

func redactObject(body []byte) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	var out bytes.Buffer
	out.WriteByte('{')
	for first := true; dec.More(); first = false {
		keyTok, err := dec.Token()
		key, isString := keyTok.(string)
		if err != nil || !isString {
			return nil, false
		}
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, false
		}
		if !first {
			out.WriteByte(',')
		}
		k, err := marshal(key)
		if err != nil {
			return nil, false
		}
		val, err := marshal(redactField(key, v))
		if err != nil {
			return nil, false
		}
		out.Write(k)
		out.WriteByte(':')
		out.Write(val)
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') || dec.More() {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	out.WriteByte('}')
	return out.Bytes(), true
}

func redactField(key string, v any) any {
	s, isString := v.(string)
	if isString && strings.HasSuffix(strings.ToLower(key), "authorization") {
		if masked := redact.String(s); masked != s {
			return masked
		}
	}
	return redact.Field(key, v)
}

func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}
