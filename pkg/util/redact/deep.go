package redact

import (
	"bytes"
	"encoding/json"
	"strings"
)

var sensitiveSuffixes = []string{"authorization", "password", "secret", "token", "api_key", "apikey"}

// SensitiveKey reports whether a map or log key names a secret: authorization,
// password, secret, token, api_key (also as a suffix, as in access_token or
// clientSecret) or exactly value. Matching ignores case and treats - as _.
func SensitiveKey(key string) bool {
	k := strings.ToLower(key)
	if strings.IndexByte(k, '-') >= 0 {
		k = strings.ReplaceAll(k, "-", "_")
	}
	if k == "value" {
		return true
	}
	for _, suffix := range sensitiveSuffixes {
		if strings.HasSuffix(k, suffix) {
			return true
		}
	}
	return false
}

// Field returns the redacted form of one key/value pair: Mask for a sensitive
// key, otherwise Any(v).
func Field(key string, v any) any {
	if SensitiveKey(key) {
		return Mask
	}
	return Any(v)
}

// Any returns a deep copy of v with every string passed through String and
// every sensitive map key replaced by Mask. Maps and slices of the common JSON
// shapes are walked; other types are returned unchanged.
func Any(v any) any {
	switch x := v.(type) {
	case string:
		return String(x)
	case map[string]any:
		return Map(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = Any(e)
		}
		return out
	case []string:
		out := make([]string, len(x))
		for i, e := range x {
			out[i] = String(e)
		}
		return out
	case map[string]string:
		out := make(map[string]string, len(x))
		for k, e := range x {
			if SensitiveKey(k) {
				out[k] = Mask
			} else {
				out[k] = String(e)
			}
		}
		return out
	default:
		return v
	}
}

// Map returns a deep, redacted copy of m. It returns nil for a nil map.
func Map(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = Field(k, v)
	}
	return out
}

// JSON returns b with every string value and sensitive key redacted. Input
// that is not valid JSON is treated as plain text and passed through String.
// Object keys come back sorted, numbers keep their original digits.
func JSON(b []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return []byte(String(string(b)))
	}
	out, err := marshal(Any(v))
	if err != nil {
		return []byte(String(string(b)))
	}
	return out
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
