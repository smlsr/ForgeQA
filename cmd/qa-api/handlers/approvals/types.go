package approvals

import (
	"encoding/base64"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

// Item is one approval of the inbox with its human summary and deep link.
type Item struct {
	ID          string               `json:"id"`
	Kind        common.ApprovalKind  `json:"kind"`
	State       common.ApprovalState `json:"state"`
	RunID       string               `json:"runId,omitempty"`
	Subject     string               `json:"subject"`
	Summary     string               `json:"summary"`
	Link        string               `json:"link"`
	RequestedBy string               `json:"requestedBy,omitempty"`
	DecidedBy   string               `json:"decidedBy,omitempty"`
	Reason      string               `json:"reason,omitempty"`
	CreatedAt   *common.Timestamp    `json:"createdAt,omitempty"`
	DecidedAt   *common.Timestamp    `json:"decidedAt,omitempty"`
	ExpiresAt   *common.Timestamp    `json:"expiresAt,omitempty"`
}

// PlanDecision is the answer of POST /v1/runs/{id}/plan.
type PlanDecision struct {
	RunID     string           `json:"runId"`
	State     string           `json:"state"`
	Actor     string           `json:"actor"`
	DecidedAt common.Timestamp `json:"decidedAt"`
}

func itemOf(rec lib.Record) Item {
	s := lib.Summarize(rec)
	it := Item{
		ID: rec.ID, Kind: rec.Kind, State: rec.State, RunID: rec.RunID, Subject: rec.Subject,
		Summary: s.Text, Link: s.Link, RequestedBy: rec.RequestedBy, DecidedBy: rec.DecidedBy, Reason: rec.Reason,
		CreatedAt: rec.CreatedAt, DecidedAt: rec.DecidedAt,
	}
	if !rec.ExpiresAt.IsZero() {
		ts := common.NewTimestamp(rec.ExpiresAt)
		it.ExpiresAt = &ts
	}
	return it
}

const cursorPrefix = "o"

// decodeCursor reads the offset a previous page encoded. The cursor is opaque
// to clients; an empty cursor is the first page.
func decodeCursor(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || !strings.HasPrefix(string(raw), cursorPrefix+":") {
		return 0, httpx.BadRequest("cursor is not valid")
	}
	n, err := strconv.Atoi(strings.TrimPrefix(string(raw), cursorPrefix+":"))
	if err != nil || n < 0 {
		return 0, httpx.BadRequest("cursor is not valid")
	}
	return n, nil
}

func encodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(cursorPrefix + ":" + strconv.Itoa(offset)))
}

// window returns the page of recs that starts at offset and the cursor of the
// next page, or "" on the last one.
func window(recs []lib.Record, offset, limit int) ([]lib.Record, string) {
	if offset >= len(recs) {
		return nil, ""
	}
	end := min(offset+limit, len(recs))
	next := ""
	if end < len(recs) {
		next = encodeCursor(end)
	}
	return recs[offset:end], next
}
