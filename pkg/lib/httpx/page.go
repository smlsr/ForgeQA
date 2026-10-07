package httpx

import (
	"net/http"
	"strconv"
)

// Page size limits of every list endpoint.
const (
	// DefaultLimit is the page size when the request has no limit.
	DefaultLimit = 50
	// MaxLimit is the largest page size; a larger limit is lowered to it.
	MaxLimit = 500

	maxCursorLen = 1024
)

// ParsePage reads ?limit and ?cursor. A missing limit is DefaultLimit and a
// limit above MaxLimit is lowered to MaxLimit. A limit that is not a positive
// integer, or a cursor longer than 1024 bytes, is a 400. The cursor is opaque:
// the handler that issued it is the only one that reads it.
func ParsePage(r *http.Request) (limit int, cursor string, err error) {
	q := r.URL.Query()
	limit = DefaultLimit
	if raw := q.Get("limit"); raw != "" {
		n, convErr := strconv.Atoi(raw)
		if convErr != nil || n < 1 {
			return 0, "", BadRequest("limit must be a positive integer")
		}
		limit = min(n, MaxLimit)
	}
	cursor = q.Get("cursor")
	if len(cursor) > maxCursorLen {
		return 0, "", BadRequest("cursor is too long")
	}
	return limit, cursor, nil
}

// Page is the envelope of every list response.
type Page[T any] struct {
	// Items is the page, never null.
	Items []T `json:"items"`
	// NextCursor is the cursor of the next page, or null on the last page.
	NextCursor *string `json:"nextCursor"`
}

// PageResponse builds the list envelope. An empty nextCursor means the last
// page and is written as null; a nil items slice is written as [].
func PageResponse[T any](items []T, nextCursor string) Page[T] {
	if items == nil {
		items = []T{}
	}
	p := Page[T]{Items: items}
	if nextCursor != "" {
		p.NextCursor = &nextCursor
	}
	return p
}
