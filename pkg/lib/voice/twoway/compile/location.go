package compile

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type bracketKind int

const (
	bracketIterate bracketKind = iota
	bracketIndex
	bracketKey
)

type bracket struct {
	kind bracketKind
	arg  string
}

type segment struct {
	name     string
	brackets []bracket
}

var (
	placeholderRe = regexp.MustCompile(`\{[^{}]*\}`)
	appRefRe      = regexp.MustCompile(`^\{APP\.(TransactionID|ServerCID|ClientCID)\}$`)
	identRe       = regexp.MustCompile(`^[A-Za-z0-9_\-]+$`)
	indexRe       = regexp.MustCompile(`^[0-9]+$`)
)

// parseLocation splits a location into dotted segments with their brackets.
// A dot inside brackets or braces belongs to the segment, so
// sessions[{APP.ClientCID}].telephony.rtp_rx has three segments.
func parseLocation(loc string) ([]segment, error) {
	if strings.TrimSpace(loc) == "" {
		return nil, fmt.Errorf("location is empty")
	}
	for _, ph := range placeholderRe.FindAllString(loc, -1) {
		if !appRefRe.MatchString(ph) {
			return nil, fmt.Errorf("placeholder %s is not one of {APP.TransactionID}, {APP.ServerCID}, {APP.ClientCID}", ph)
		}
	}
	var parts []string
	depth, start := 0, 0
	for i, r := range loc {
		switch r {
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced %q at offset %d", string(r), i)
			}
		case '.':
			if depth == 0 {
				parts = append(parts, loc[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unbalanced brackets")
	}
	parts = append(parts, loc[start:])
	segs := make([]segment, 0, len(parts))
	for _, p := range parts {
		seg, err := parseSegment(p)
		if err != nil {
			return nil, err
		}
		segs = append(segs, seg)
	}
	return segs, nil
}

func parseSegment(p string) (segment, error) {
	if p == "" {
		return segment{}, fmt.Errorf("empty path segment")
	}
	open := strings.IndexByte(p, '[')
	name, rest := p, ""
	if open >= 0 {
		name, rest = p[:open], p[open:]
	}
	if !identRe.MatchString(name) && !appRefRe.MatchString(name) {
		return segment{}, fmt.Errorf("segment %q has no valid name", p)
	}
	seg := segment{name: name}
	for rest != "" {
		if rest[0] != '[' {
			return segment{}, fmt.Errorf("unexpected %q after bracket in %q", rest, p)
		}
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			return segment{}, fmt.Errorf("unbalanced brackets in %q", p)
		}
		arg := rest[1:end]
		switch {
		case arg == "":
			seg.brackets = append(seg.brackets, bracket{kind: bracketIterate})
		case indexRe.MatchString(arg):
			seg.brackets = append(seg.brackets, bracket{kind: bracketIndex, arg: arg})
		default:
			seg.brackets = append(seg.brackets, bracket{kind: bracketKey, arg: arg})
		}
		rest = rest[end+1:]
	}
	return seg, nil
}

// leaf returns the last segment name of a location, or "" when it does not parse.
func leaf(loc string) string {
	segs, err := parseLocation(loc)
	if err != nil {
		return ""
	}
	return segs[len(segs)-1].name
}

// normalize reduces a location to its shape so that elements[0].text,
// elements[].text and sessions[{APP.ClientCID}].x, sessions[<cid>].x compare
// equal: every bracket becomes [].
func normalize(loc string) string {
	segs, err := parseLocation(loc)
	if err != nil {
		return strings.TrimSpace(loc)
	}
	parts := make([]string, len(segs))
	for i, s := range segs {
		parts[i] = s.name + strings.Repeat("[]", len(s.brackets))
	}
	return strings.Join(parts, ".")
}

// resolves reports whether the location addresses a value in a decoded JSON
// sample. An iterate bracket needs one element that resolves the rest; a map
// key that is a placeholder or a <name> stands for any key.
func resolves(sample any, segs []segment) bool {
	if len(segs) == 0 {
		return true
	}
	obj, ok := sample.(map[string]any)
	if !ok {
		return false
	}
	val, ok := obj[segs[0].name]
	if !ok {
		return false
	}
	return resolveBrackets(val, segs[0].brackets, segs[1:])
}

func resolveBrackets(val any, brs []bracket, rest []segment) bool {
	if len(brs) == 0 {
		return resolves(val, rest)
	}
	b := brs[0]
	switch v := val.(type) {
	case []any:
		switch b.kind {
		case bracketIterate:
			for _, el := range v {
				if resolveBrackets(el, brs[1:], rest) {
					return true
				}
			}
		case bracketIndex:
			if i, err := strconv.Atoi(b.arg); err == nil && i < len(v) {
				return resolveBrackets(v[i], brs[1:], rest)
			}
		}
	case map[string]any:
		if b.kind != bracketKey {
			return false
		}
		if strings.HasPrefix(b.arg, "{") || strings.HasPrefix(b.arg, "<") {
			for _, el := range v {
				if resolveBrackets(el, brs[1:], rest) {
					return true
				}
			}
			return false
		}
		if el, ok := v[b.arg]; ok {
			return resolveBrackets(el, brs[1:], rest)
		}
	}
	return false
}

func decodeSample(raw []byte) (any, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return v, nil
}
