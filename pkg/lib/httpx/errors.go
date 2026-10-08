package httpx

import (
	"encoding/json"
	"errors"
	"net/http"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Error codes of the API error body. The status of each code is fixed here so
// a handler states the code and the response status follows.
const (
	CodeBadRequest          = "bad_request"
	CodeUnauthorized        = "unauthorized"
	CodeForbidden           = "forbidden"
	CodeNotFound            = "not_found"
	CodeMethodNotAllowed    = "method_not_allowed"
	CodeConflict            = "conflict"
	CodeIdempotencyConflict = "idempotency_conflict"
	CodePayloadTooLarge     = "payload_too_large"
	CodeUnprocessable       = "unprocessable"
	CodeRateLimited         = "rate_limited"
	CodeInternal            = "internal"
)

var statusOf = map[string]int{
	CodeBadRequest:          http.StatusBadRequest,
	CodeUnauthorized:        http.StatusUnauthorized,
	CodeForbidden:           http.StatusForbidden,
	CodeNotFound:            http.StatusNotFound,
	CodeMethodNotAllowed:    http.StatusMethodNotAllowed,
	CodeConflict:            http.StatusConflict,
	CodeIdempotencyConflict: http.StatusConflict,
	CodePayloadTooLarge:     http.StatusRequestEntityTooLarge,
	CodeUnprocessable:       http.StatusUnprocessableEntity,
	CodeRateLimited:         http.StatusTooManyRequests,
	CodeInternal:            http.StatusInternalServerError,
}

// Error is an API error: an HTTP status and the {"code","message"} body.
type Error struct {
	// Status is the HTTP status code.
	Status int
	// Code is the machine readable code of the body, such as "not_found".
	Code string
	// Message is the human readable reason. It never carries a secret, a token
	// or a name from another tenant.
	Message string
}

// Error returns "code: message".
func (e *Error) Error() string { return e.Code + ": " + e.Message }

// E builds an Error for code. The status comes from the code; an unknown code
// is a 500.
func E(code, msg string) *Error {
	status, ok := statusOf[code]
	if !ok {
		status = http.StatusInternalServerError
	}
	return &Error{Status: status, Code: code, Message: msg}
}

// BadRequest is a 400 bad_request.
func BadRequest(msg string) *Error { return E(CodeBadRequest, msg) }

// Unauthorized is a 401 unauthorized.
func Unauthorized(msg string) *Error { return E(CodeUnauthorized, msg) }

// Forbidden is a 403 forbidden.
func Forbidden(msg string) *Error { return E(CodeForbidden, msg) }

// NotFound is a 404 not_found.
func NotFound(msg string) *Error { return E(CodeNotFound, msg) }

// Conflict is a 409 conflict.
func Conflict(msg string) *Error { return E(CodeConflict, msg) }

// Unprocessable is a 422 unprocessable.
func Unprocessable(msg string) *Error { return E(CodeUnprocessable, msg) }

// Internal is a 500 internal.
func Internal(msg string) *Error { return E(CodeInternal, msg) }

// errorBody is the wire form of every error response.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WriteJSON writes v as the JSON body of a response with status.
func WriteJSON(w http.ResponseWriter, status int, v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, CodeInternal, "response could not be encoded")
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(payload)
	return err
}

// WriteError writes {"code","message"} with status.
func WriteError(w http.ResponseWriter, status int, code, msg string) {
	payload, err := json.Marshal(errorBody{Code: code, Message: msg})
	if err != nil {
		http.Error(w, msg, status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

// WriteErr writes err as an error response. An *Error keeps its status, code
// and message; any other error is logged and becomes a 500 "internal" with a
// generic message.
func WriteErr(w http.ResponseWriter, r *http.Request, err error) {
	var he *Error
	if errors.As(err, &he) {
		WriteError(w, he.Status, he.Code, he.Message)
		return
	}
	l := log.FromCtx(r.Context())
	l.Error().Err(err).Msg("handler_error")
	WriteError(w, http.StatusInternalServerError, CodeInternal, "internal error")
}

// HandlerFunc is an HTTP handler that reports failure by returning an error.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Handle adapts h to http.HandlerFunc: a returned error is written by WriteErr.
func Handle(h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			WriteErr(w, r, err)
		}
	}
}
