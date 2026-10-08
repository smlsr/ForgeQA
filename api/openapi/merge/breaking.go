package merge

import (
	"fmt"
	"sort"
	"strings"
)

// Breaking compares two merged documents and lists every change that an older
// client would notice: a removed operation, a removed or narrowed response
// field, a removed request field, a request field that became required, a
// changed type and a removed enum value in a request. Adding an operation, an
// optional request field or a response field is not listed. Each line names the
// operation and the field, for example
//
//	GET /v1/projects: response 200: field items[].name removed
func Breaking(oldDoc, newDoc map[string]any) []string {
	c := &comparer{oldDoc: oldDoc, newDoc: newDoc}
	oldOps := operationMap(oldDoc)
	newOps := operationMap(newDoc)
	keys := make([]string, 0, len(oldOps))
	for k := range oldOps {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		newOp, ok := newOps[key]
		if !ok {
			c.add("%s: operation removed", key)
			continue
		}
		c.compareOperation(key, oldOps[key], newOp)
	}
	sort.Strings(c.out)
	return c.out
}

type comparer struct {
	oldDoc, newDoc map[string]any
	out            []string
}

func (c *comparer) add(format string, args ...any) {
	c.out = append(c.out, fmt.Sprintf(format, args...))
}

func operationMap(doc map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	paths, _ := doc["paths"].(map[string]any)
	for route, rawItem := range paths {
		item, _ := rawItem.(map[string]any)
		for _, method := range Methods {
			if op, ok := item[method].(map[string]any); ok {
				out[strings.ToUpper(method)+" "+route] = op
			}
		}
	}
	return out
}

func (c *comparer) compareOperation(key string, oldOp, newOp map[string]any) {
	oldResp, _ := oldOp["responses"].(map[string]any)
	newResp, _ := newOp["responses"].(map[string]any)
	statuses := make([]string, 0, len(oldResp))
	for s := range oldResp {
		statuses = append(statuses, s)
	}
	sort.Strings(statuses)
	for _, status := range statuses {
		oldSchema := c.bodySchema(c.oldDoc, oldResp[status])
		if oldSchema == nil {
			continue
		}
		nr, ok := newResp[status]
		if !ok {
			c.add("%s: response %s removed", key, status)
			continue
		}
		newSchema := c.bodySchema(c.newDoc, nr)
		if newSchema == nil {
			c.add("%s: response %s: body removed", key, status)
			continue
		}
		w := &schemaWalk{c: c, where: fmt.Sprintf("%s: response %s", key, status), response: true, seen: map[string]bool{}}
		w.compare("", oldSchema, newSchema)
	}

	if c.bodyRequired(c.newDoc, newOp) && !c.bodyRequired(c.oldDoc, oldOp) {
		c.add("%s: request body became required", key)
	}
	oldBody := c.requestSchema(c.oldDoc, oldOp)
	newBody := c.requestSchema(c.newDoc, newOp)
	if oldBody != nil && newBody != nil {
		w := &schemaWalk{c: c, where: key + ": request", seen: map[string]bool{}}
		w.compare("", oldBody, newBody)
	}
	c.compareParameters(key, oldOp, newOp)
}

func (c *comparer) compareParameters(key string, oldOp, newOp map[string]any) {
	oldParams := c.parameterMap(c.oldDoc, oldOp)
	newParams := c.parameterMap(c.newDoc, newOp)
	names := make([]string, 0, len(newParams))
	for n := range newParams {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		np := newParams[name]
		op, existed := oldParams[name]
		if np["required"] == true && (!existed || op["required"] != true) {
			c.add("%s: request parameter %s became required", key, name)
		}
	}
}

func (c *comparer) parameterMap(doc, op map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, raw := range asList(op["parameters"]) {
		p, _ := resolve(doc, raw).(map[string]any)
		name, _ := p["name"].(string)
		in, _ := p["in"].(string)
		if name != "" {
			out[in+" "+name] = p
		}
	}
	return out
}

func (c *comparer) bodySchema(doc map[string]any, resp any) map[string]any {
	r, _ := resolve(doc, resp).(map[string]any)
	return jsonSchema(doc, r["content"])
}

func (c *comparer) requestSchema(doc, op map[string]any) map[string]any {
	body, _ := resolve(doc, op["requestBody"]).(map[string]any)
	return jsonSchema(doc, body["content"])
}

func (c *comparer) bodyRequired(doc, op map[string]any) bool {
	body, _ := resolve(doc, op["requestBody"]).(map[string]any)
	return body["required"] == true
}

func jsonSchema(doc map[string]any, content any) map[string]any {
	m, _ := content.(map[string]any)
	media, _ := m["application/json"].(map[string]any)
	if media == nil {
		return nil
	}
	s, _ := media["schema"].(map[string]any)
	return s
}

// resolve follows a local $ref chain in doc.
func resolve(doc map[string]any, v any) any {
	for i := 0; i < 32; i++ {
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		ref, ok := m["$ref"].(string)
		if !ok || !strings.HasPrefix(ref, "#/") {
			return v
		}
		var cur any = doc
		for _, part := range strings.Split(ref[2:], "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			next, ok := cur.(map[string]any)
			if !ok {
				return nil
			}
			cur = next[part]
		}
		v = cur
	}
	return v
}

// maxPathLen stops the walk of a recursive schema.
const maxPathLen = 160

type schemaWalk struct {
	c        *comparer
	where    string
	response bool
	seen     map[string]bool
}

// compare walks the old and new schema together. A field that exists in both
// is compared; one that only exists in the old schema is reported.
func (w *schemaWalk) compare(path string, oldS, newS map[string]any) {
	if len(path) > maxPathLen {
		return
	}
	oldRef, _ := oldS["$ref"].(string)
	newRef, _ := newS["$ref"].(string)
	if oldRef != "" {
		memo := path + "|" + oldRef + "|" + newRef
		if w.seen[memo] {
			return
		}
		w.seen[memo] = true
	}
	o := flatten(w.c.oldDoc, oldS, 0)
	n := flatten(w.c.newDoc, newS, 0)
	if o == nil || n == nil {
		return
	}
	w.compareType(path, o, n)
	if !w.response {
		w.compareEnum(path, o, n)
	}

	oldProps, _ := o["properties"].(map[string]any)
	newProps, _ := n["properties"].(map[string]any)
	names := make([]string, 0, len(oldProps))
	for name := range oldProps {
		names = append(names, name)
	}
	sort.Strings(names)
	oldReq := stringSet(o["required"])
	newReq := stringSet(n["required"])
	for _, name := range names {
		field := join(path, name)
		np, ok := newProps[name]
		if !ok {
			w.c.add("%s: field %s removed", w.where, field)
			continue
		}
		if w.response && oldReq[name] && !newReq[name] {
			w.c.add("%s: field %s is no longer always present", w.where, field)
		}
		op, _ := oldProps[name].(map[string]any)
		npm, _ := np.(map[string]any)
		w.compare(field, op, npm)
	}
	if !w.response {
		reqNames := make([]string, 0, len(newReq))
		for name := range newReq {
			reqNames = append(reqNames, name)
		}
		sort.Strings(reqNames)
		for _, name := range reqNames {
			if !oldReq[name] {
				w.c.add("%s: field %s became required", w.where, join(path, name))
			}
		}
	}

	if oi, ok := o["items"].(map[string]any); ok {
		if ni, ok := n["items"].(map[string]any); ok {
			w.compare(path+"[]", oi, ni)
		}
	}

	w.compareAdditional(path, o, n)
}

// compareAdditional compares the value schema of additionalProperties and
// reports a map that stopped accepting (or returning) extra keys.
func (w *schemaWalk) compareAdditional(path string, o, n map[string]any) {
	oa, nb := o["additionalProperties"], n["additionalProperties"]
	if oa == nil || oa == false {
		return
	}
	field := path
	if field == "" {
		field = "(body)"
	}
	if nb == false {
		w.c.add("%s: field %s no longer allows additional properties", w.where, field)
		return
	}
	os, ok := oa.(map[string]any)
	if !ok {
		return
	}
	if ns, ok := nb.(map[string]any); ok {
		w.compare(path+"{}", os, ns)
	}
}

const maxAllOfDepth = 16

// flatten resolves s and folds every allOf branch into one schema, so the
// walk sees the properties, required names, type, enum, items and
// additionalProperties that the branches contribute together.
func flatten(doc map[string]any, s any, depth int) map[string]any {
	r, _ := resolve(doc, s).(map[string]any)
	if r == nil {
		return nil
	}
	branches := asList(r["allOf"])
	if len(branches) == 0 || depth > maxAllOfDepth {
		return r
	}
	out := map[string]any{}
	for k, v := range r {
		if k != "allOf" {
			out[k] = v
		}
	}
	for _, b := range branches {
		f := flatten(doc, b, depth+1)
		if f == nil {
			continue
		}
		mergeSchema(out, f)
	}
	return out
}

func mergeSchema(dst, src map[string]any) {
	if sp, ok := src["properties"].(map[string]any); ok {
		dp, _ := dst["properties"].(map[string]any)
		merged := map[string]any{}
		for k, v := range dp {
			merged[k] = v
		}
		for k, v := range sp {
			if prev, dup := merged[k]; dup {
				merged[k] = map[string]any{"allOf": []any{prev, v}}
			} else {
				merged[k] = v
			}
		}
		dst["properties"] = merged
	}
	if sr := asList(src["required"]); len(sr) > 0 {
		dst["required"] = append(append([]any{}, asList(dst["required"])...), sr...)
	}
	for _, k := range []string{"type", "enum", "items", "additionalProperties"} {
		if _, has := dst[k]; !has {
			if v, ok := src[k]; ok {
				dst[k] = v
			}
		}
	}
}

func (w *schemaWalk) compareType(path string, o, n map[string]any) {
	ot, nt := typeSet(o), typeSet(n)
	if len(ot) == 0 || len(nt) == 0 || equalSets(ot, nt) {
		return
	}
	field := path
	if field == "" {
		field = "(body)"
	}
	w.c.add("%s: field %s changed type from %s to %s", w.where, field, joinSet(ot), joinSet(nt))
}

func (w *schemaWalk) compareEnum(path string, o, n map[string]any) {
	oe, _ := o["enum"].([]any)
	ne, _ := n["enum"].([]any)
	if len(oe) == 0 || len(ne) == 0 {
		return
	}
	have := map[string]bool{}
	for _, v := range ne {
		have[fmt.Sprint(v)] = true
	}
	for _, v := range oe {
		if !have[fmt.Sprint(v)] {
			w.c.add("%s: field %s no longer accepts %v", w.where, path, v)
		}
	}
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func stringSet(v any) map[string]bool {
	out := map[string]bool{}
	for _, e := range asList(v) {
		if s, ok := e.(string); ok {
			out[s] = true
		}
	}
	return out
}

func typeSet(s map[string]any) map[string]bool {
	switch t := s["type"].(type) {
	case string:
		return map[string]bool{t: true}
	case []any:
		return stringSet(t)
	}
	return nil
}

func equalSets(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func joinSet(s map[string]bool) string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, "|")
}
