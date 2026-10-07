package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// EventIgnoredBodyTenantFields is the debug log event written when a request
// body carried a tenant or project key that DecodeJSON dropped.
const EventIgnoredBodyTenantFields = "ignored_body_tenant_fields"

// ignoredBodyKeys are the top-level body keys DecodeJSON drops. Tenant comes
// from the token and project from the path or X-Forge-Project; a client can
// never choose either in a body.
var ignoredBodyKeys = map[string]bool{
	"tenant_id":    true,
	"tenantId":     true,
	"project_id":   true,
	"projectId":    true,
	"subtenant_id": true,
	"subTenantId":  true,
}

// DecodeOption changes how DecodeJSON reads a body.
type DecodeOption func(*decodeOptions)

type decodeOptions struct{ strict bool }

// Strict makes DecodeJSON reject a body that has a field v does not declare.
// Tenant and project keys are dropped before that check, so they never count
// as unknown.
func Strict() DecodeOption { return func(o *decodeOptions) { o.strict = true } }

// DecodeJSON reads the JSON body of r into v. It reads at most maxBytes (a
// larger body is a 413 payload_too_large), drops the top-level keys tenant_id,
// tenantId, project_id, projectId, subtenant_id and subTenantId (ignored, not
// rejected) and logs their names, never their values, at debug level as
// ignored_body_tenant_fields. A missing body, malformed JSON, trailing data,
// or (with Strict) an unknown field is a 400 bad_request. The returned error
// is always an *Error.
func DecodeJSON(r *http.Request, v any, maxBytes int64, opts ...DecodeOption) error {
	var o decodeOptions
	for _, opt := range opts {
		opt(&o)
	}
	if r.Body == nil {
		return BadRequest("request body is required")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return BadRequest("request body could not be read")
	}
	if int64(len(raw)) > maxBytes {
		return E(CodePayloadTooLarge, "request body is too large")
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return BadRequest("request body is required")
	}
	if raw[0] == '{' {
		raw, err = dropTenantKeys(r, raw)
		if err != nil {
			return BadRequest("request body is not valid JSON")
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if o.strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(v); err != nil {
		return BadRequest("request body does not match the expected shape")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return BadRequest("request body has data after the JSON value")
	}
	return nil
}

func dropTenantKeys(r *http.Request, raw []byte) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	var dropped []string
	for k := range obj {
		if ignoredBodyKeys[k] {
			dropped = append(dropped, k)
			delete(obj, k)
		}
	}
	if len(dropped) == 0 {
		return raw, nil
	}
	sort.Strings(dropped)
	l := log.FromCtx(r.Context())
	l.Debug().Strs("keys", dropped).Msg(EventIgnoredBodyTenantFields)
	return json.Marshal(obj)
}
