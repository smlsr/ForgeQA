package observe

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const maxLineBytes = 8192

var timeKeys = []string{"time", "ts", "timestamp", "@timestamp", "t"}

// ParseLine splits a log line into fields. A line that is a JSON object yields
// its scalar members (nested objects become dotted keys); any other line yields
// its key=value tokens (values may be double-quoted). A timestamp found in the
// "time", "ts" or "timestamp" field, or as an RFC 3339 first token, is returned
// as t; otherwise t is zero.
func ParseLine(line string) (fields map[string]string, t time.Time) {
	line = strings.TrimRight(line, "\r\n")
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "{") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
			fields = map[string]string{}
			flatten("", obj, fields, 0)
			return fields, timeFrom(fields, line)
		}
	}
	fields = parseLogfmt(line)
	return fields, timeFrom(fields, line)
}

func timeFrom(fields map[string]string, line string) time.Time {
	for _, k := range timeKeys {
		if v, ok := fields[k]; ok {
			if t, ok := parseTime(v); ok {
				return t
			}
		}
	}
	if first, _, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
		if t, ok := parseTime(first); ok {
			return t
		}
	}
	return time.Time{}
}

func parseTime(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 1e9 {
		switch {
		case n >= 1e18:
			return time.Unix(0, n).UTC(), true
		case n >= 1e15:
			return time.UnixMicro(n).UTC(), true
		case n >= 1e12:
			return time.UnixMilli(n).UTC(), true
		default:
			return time.Unix(n, 0).UTC(), true
		}
	}
	return time.Time{}, false
}

func flatten(prefix string, v any, out map[string]string, depth int) {
	switch x := v.(type) {
	case map[string]any:
		if depth >= 3 {
			return
		}
		for k, e := range x {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			flatten(key, e, out, depth+1)
		}
	case string:
		out[prefix] = x
	case float64:
		out[prefix] = strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		out[prefix] = strconv.FormatBool(x)
	case nil:
	default:
		out[prefix] = fmt.Sprint(x)
	}
}

func parseLogfmt(line string) map[string]string {
	fields := map[string]string{}
	i := 0
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		start := i
		for i < len(line) && line[i] != ' ' && line[i] != '\t' && line[i] != '=' {
			i++
		}
		key := line[start:i]
		if i >= len(line) || line[i] != '=' {
			continue
		}
		i++
		var val string
		if i < len(line) && line[i] == '"' {
			end := i + 1
			for end < len(line) && (line[end] != '"' || line[end-1] == '\\') {
				end++
			}
			if end > len(line) {
				end = len(line)
			}
			raw := line[i:min(end+1, len(line))]
			if u, err := strconv.Unquote(raw); err == nil {
				val = u
			} else {
				val = strings.Trim(raw, `"`)
			}
			i = min(end+1, len(line))
		} else {
			vs := i
			for i < len(line) && line[i] != ' ' && line[i] != '\t' {
				i++
			}
			val = line[vs:i]
		}
		if key != "" {
			fields[key] = val
		}
	}
	return fields
}

// newLine builds a LogLine from raw text. at is used when the text carries no time.
func newLine(text string, at time.Time) LogLine {
	if len(text) > maxLineBytes {
		text = text[:maxLineBytes] + "..."
	}
	fields, t := ParseLine(text)
	if t.IsZero() {
		t = at
	}
	return LogLine{Time: t, Text: text, Fields: fields}
}
