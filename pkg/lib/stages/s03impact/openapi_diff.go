package s03impact

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Change values of an API operation. They are the enum of schemas/stage-S03.json.
const (
	ChangeAdded    = "added"
	ChangeChanged  = "changed"
	ChangeRemoved  = "removed"
	ChangeBreaking = "breaking"
)

// OpChange is one API operation that differs between two versions of a spec.
type OpChange struct {
	Method string
	Path   string
	Change string
	// Reasons say why an operation is breaking.
	Reasons []string
}

// APIDiffer compares two versions of an OpenAPI document.
type APIDiffer interface {
	Name() string
	Diff(ctx context.Context, base, head []byte) ([]OpChange, error)
}

// BuiltinDiffer classifies spec changes in Go. It resolves local $ref values
// and flags as breaking: a removed operation's response codes, a removed or
// retyped response property, a removed response code, a new required parameter
// or request property, a parameter that became required, a retyped parameter or
// request property and a request body that became required. The oasdiff binary
// finds more; this covers what the worker does without it.
type BuiltinDiffer struct{}

// Name implements APIDiffer.
func (BuiltinDiffer) Name() string { return "builtin" }

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

type specDoc struct {
	root map[string]any
}

func parseSpec(raw []byte) (*specDoc, error) {
	var doc any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("s03impact: parse OpenAPI: %w", err)
	}
	root, _ := normalize(doc).(map[string]any)
	if root == nil {
		return nil, fmt.Errorf("s03impact: OpenAPI document is empty")
	}
	if _, ok := root["openapi"]; !ok {
		if _, ok := root["swagger"]; !ok {
			return nil, fmt.Errorf("s03impact: not an OpenAPI document: no openapi or swagger key")
		}
	}
	return &specDoc{root: root}, nil
}

// normalize turns every YAML map into map[string]any: response codes such as
// 200 are integer keys in YAML and string keys in JSON.
func normalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = normalize(x)
		}
		return t
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[fmt.Sprint(k)] = normalize(x)
		}
		return out
	case []any:
		for i, x := range t {
			t[i] = normalize(x)
		}
		return t
	}
	return v
}

// operations returns "METHOD path" -> operation object.
func (d *specDoc) operations() map[string]map[string]any {
	out := map[string]map[string]any{}
	paths, _ := d.root["paths"].(map[string]any)
	for p, item := range paths {
		im, _ := item.(map[string]any)
		for _, m := range httpMethods {
			if op, ok := im[m].(map[string]any); ok {
				merged := map[string]any{}
				for k, v := range op {
					merged[k] = v
				}
				if params, ok := im["parameters"]; ok {
					merged["parameters"] = append(asSlice(params), asSlice(op["parameters"])...)
				}
				out[strings.ToUpper(m)+" "+p] = merged
			}
		}
	}
	return out
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// resolve follows local $ref values, at most 16 deep, and returns the object.
func (d *specDoc) resolve(v any) any {
	for i := 0; i < 16; i++ {
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		ref, ok := m["$ref"].(string)
		if !ok || !strings.HasPrefix(ref, "#/") {
			return v
		}
		var cur any = d.root
		for _, seg := range strings.Split(ref[2:], "/") {
			seg = strings.NewReplacer("~1", "/", "~0", "~").Replace(seg)
			cm, ok := cur.(map[string]any)
			if !ok {
				return v
			}
			cur = cm[seg]
		}
		v = cur
	}
	return v
}

// expand returns v with every local $ref replaced by its target, so two
// versions compare by meaning. Cycles stop at depth.
func (d *specDoc) expand(v any, depth int) any {
	if depth > 12 {
		return nil
	}
	v = d.resolve(v)
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = d.expand(x, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = d.expand(x, depth+1)
		}
		return out
	}
	return v
}

// Diff implements APIDiffer.
func (BuiltinDiffer) Diff(_ context.Context, base, head []byte) ([]OpChange, error) {
	bd, err := parseSpec(base)
	if err != nil {
		return nil, err
	}
	hd, err := parseSpec(head)
	if err != nil {
		return nil, err
	}
	bops, hops := bd.operations(), hd.operations()
	keys := map[string]bool{}
	for k := range bops {
		keys[k] = true
	}
	for k := range hops {
		keys[k] = true
	}
	var out []OpChange
	for k := range keys {
		method, p, _ := strings.Cut(k, " ")
		b, inBase := bops[k]
		h, inHead := hops[k]
		switch {
		case !inBase:
			out = append(out, OpChange{Method: method, Path: p, Change: ChangeAdded})
		case !inHead:
			out = append(out, OpChange{Method: method, Path: p, Change: ChangeRemoved, Reasons: []string{"operation removed"}})
		default:
			be, he := bd.expand(b, 0), hd.expand(h, 0)
			if reflect.DeepEqual(be, he) {
				continue
			}
			reasons := breakingReasons(be.(map[string]any), he.(map[string]any))
			c := OpChange{Method: method, Path: p, Change: ChangeChanged}
			if len(reasons) > 0 {
				c.Change, c.Reasons = ChangeBreaking, reasons
			}
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	return out, nil
}

func breakingReasons(base, head map[string]any) []string {
	var r []string
	r = append(r, responseBreaks(base, head)...)
	r = append(r, parameterBreaks(base, head)...)
	r = append(r, requestBodyBreaks(base, head)...)
	return r
}

func responseBreaks(base, head map[string]any) []string {
	var r []string
	bres, _ := base["responses"].(map[string]any)
	hres, _ := head["responses"].(map[string]any)
	for code, bv := range bres {
		hv, ok := hres[code]
		if !ok {
			r = append(r, "response "+code+" removed")
			continue
		}
		for media, bs := range mediaSchemas(bv) {
			hs, ok := mediaSchemas(hv)[media]
			if !ok {
				r = append(r, "response "+code+" media type "+media+" removed")
				continue
			}
			r = append(r, schemaBreaks("response "+code, bs, hs, false)...)
		}
	}
	sort.Strings(r)
	return r
}

func mediaSchemas(resp any) map[string]any {
	out := map[string]any{}
	m, _ := resp.(map[string]any)
	content, _ := m["content"].(map[string]any)
	for media, v := range content {
		if mm, ok := v.(map[string]any); ok {
			out[media] = mm["schema"]
		}
	}
	if s, ok := m["schema"]; ok {
		out["*/*"] = s
	}
	return out
}

// schemaBreaks compares two expanded schemas. request is true for input, where
// new required properties break and removed properties do not; for output the
// opposite holds.
func schemaBreaks(where string, base, head any, request bool) []string {
	bm, _ := base.(map[string]any)
	hm, _ := head.(map[string]any)
	if bm == nil || hm == nil {
		return nil
	}
	var r []string
	if bt, ht := typeOf(bm), typeOf(hm); bt != "" && ht != "" && bt != ht {
		r = append(r, fmt.Sprintf("%s type changed from %s to %s", where, bt, ht))
		return r
	}
	bp, _ := bm["properties"].(map[string]any)
	hp, _ := hm["properties"].(map[string]any)
	hreq := stringSet(hm["required"])
	breq := stringSet(bm["required"])
	for name, bv := range bp {
		hv, ok := hp[name]
		if !ok {
			if !request {
				kind := "property"
				if breq[name] {
					kind = "required property"
				}
				r = append(r, fmt.Sprintf("%s %s %s removed", where, kind, name))
			}
			continue
		}
		r = append(r, schemaBreaks(where+"."+name, bv, hv, request)...)
		if request && hreq[name] && !breq[name] {
			r = append(r, fmt.Sprintf("%s property %s became required", where, name))
		}
	}
	if request {
		for name := range hp {
			if _, ok := bp[name]; !ok && hreq[name] {
				r = append(r, fmt.Sprintf("%s new required property %s", where, name))
			}
		}
	}
	if bi, ok := bm["items"]; ok {
		r = append(r, schemaBreaks(where+"[]", bi, hm["items"], request)...)
	}
	return r
}

func typeOf(m map[string]any) string {
	s, _ := m["type"].(string)
	return s
}

func stringSet(v any) map[string]bool {
	out := map[string]bool{}
	for _, x := range asSlice(v) {
		if s, ok := x.(string); ok {
			out[s] = true
		}
	}
	return out
}

func parameterBreaks(base, head map[string]any) []string {
	key := func(p map[string]any) string { return fmt.Sprint(p["in"], ":", p["name"]) }
	index := func(v any) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range asSlice(v) {
			if p, ok := x.(map[string]any); ok {
				out[key(p)] = p
			}
		}
		return out
	}
	bp, hp := index(base["parameters"]), index(head["parameters"])
	var r []string
	for k, h := range hp {
		b, ok := bp[k]
		required, _ := h["required"].(bool)
		if !ok {
			if required {
				r = append(r, "new required parameter "+k)
			}
			continue
		}
		if was, _ := b["required"].(bool); required && !was {
			r = append(r, "parameter "+k+" became required")
		}
		r = append(r, schemaBreaks("parameter "+k, b["schema"], h["schema"], true)...)
	}
	sort.Strings(r)
	return r
}

func requestBodyBreaks(base, head map[string]any) []string {
	bb, _ := base["requestBody"].(map[string]any)
	hb, _ := head["requestBody"].(map[string]any)
	if hb == nil {
		return nil
	}
	hreq, _ := hb["required"].(bool)
	if bb == nil {
		if hreq {
			return []string{"required request body added"}
		}
		return nil
	}
	var r []string
	if was, _ := bb["required"].(bool); hreq && !was {
		r = append(r, "request body became required")
	}
	for media, bs := range mediaSchemas(bb) {
		if hs, ok := mediaSchemas(hb)[media]; ok {
			r = append(r, schemaBreaks("request body", bs, hs, true)...)
		}
	}
	sort.Strings(r)
	return r
}

// toAPIChange converts a classified operation to the stage output type.
func (o OpChange) toAPIChange() common.APIOperationChange {
	return common.APIOperationChange{Method: o.Method, Path: o.Path, Change: o.Change}
}

// opTags returns the tags of an operation of a spec, for area rules.
func opTags(raw []byte, method, path string) []string {
	d, err := parseSpec(raw)
	if err != nil {
		return nil
	}
	op, ok := d.operations()[method+" "+path]
	if !ok {
		return nil
	}
	var tags []string
	for _, t := range asSlice(op["tags"]) {
		if s, ok := t.(string); ok {
			tags = append(tags, s)
		}
	}
	return tags
}
