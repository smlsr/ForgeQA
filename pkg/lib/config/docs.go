package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Doc is one configuration document decoded from JSON: nested maps, slices,
// strings, float64, bool and nil.
type Doc = map[string]any

func cloneValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = cloneValue(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = cloneValue(x)
		}
		return out
	default:
		return v
	}
}

// merge overlays src on dst: objects merge key by key, every other value
// (scalars and arrays) is replaced as a whole. It returns dst.
func merge(dst, src Doc) Doc {
	if dst == nil {
		dst = Doc{}
	}
	for k, sv := range src {
		sm, sIsMap := sv.(map[string]any)
		dm, dIsMap := dst[k].(map[string]any)
		if sIsMap && dIsMap {
			dst[k] = merge(dm, sm)
			continue
		}
		dst[k] = cloneValue(sv)
	}
	return dst
}

// leaves returns the dotted path of every leaf of d, mapped to its value. A
// leaf is a scalar, an array, or an empty object.
func leaves(d Doc) map[string]any {
	out := map[string]any{}
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for k, v := range m {
			path := k
			if prefix != "" {
				path = prefix + "." + k
			}
			if sub, ok := v.(map[string]any); ok && len(sub) > 0 {
				walk(path, sub)
				continue
			}
			out[path] = v
		}
	}
	walk("", d)
	return out
}

func decodeDoc(raw []byte) (Doc, error) {
	var d Doc
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("%w: body is not a JSON object: %v", ErrInvalid, err)
	}
	if d == nil {
		return nil, fmt.Errorf("%w: body is not a JSON object", ErrInvalid)
	}
	return d, nil
}

// canonical encodes d with sorted keys, so equal documents have equal bytes.
func canonical(d Doc) []byte {
	b, _ := json.Marshal(d)
	return b
}

// Change is one difference between two documents.
type Change struct {
	// Path is the JSON pointer of the changed key.
	Path string `json:"path"`
	// Op is add, remove or replace.
	Op string `json:"op"`
	// From is the previous value, absent for add.
	From json.RawMessage `json:"from,omitempty"`
	// To is the new value, absent for remove.
	To json.RawMessage `json:"to,omitempty"`
}

// Diff lists what changed from a to b, sorted by path. Objects are compared key
// by key; arrays and scalars are replaced as a whole.
func Diff(a, b Doc) []Change {
	var out []Change
	diffObjects("", a, b, &out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	if out == nil {
		out = []Change{}
	}
	return out
}

var pointerEscaper = strings.NewReplacer("~", "~0", "/", "~1")

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func diffObjects(prefix string, a, b map[string]any, out *[]Change) {
	for k, av := range a {
		path := prefix + "/" + pointerEscaper.Replace(k)
		bv, ok := b[k]
		if !ok {
			*out = append(*out, Change{Path: path, Op: "remove", From: raw(av)})
			continue
		}
		am, aMap := av.(map[string]any)
		bm, bMap := bv.(map[string]any)
		if aMap && bMap {
			diffObjects(path, am, bm, out)
			continue
		}
		if !reflect.DeepEqual(av, bv) {
			*out = append(*out, Change{Path: path, Op: "replace", From: raw(av), To: raw(bv)})
		}
	}
	for k, bv := range b {
		if _, ok := a[k]; !ok {
			*out = append(*out, Change{Path: prefix + "/" + pointerEscaper.Replace(k), Op: "add", To: raw(bv)})
		}
	}
}
