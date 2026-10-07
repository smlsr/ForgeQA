package clarifications

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

// RiskNote is the text every assumed clarification carries beside risk=true.
const RiskNote = "Assumed without a human answer: the result rests on guesses nobody confirmed. Review it before relying on it."

// RunLink points at the run the questions belong to.
type RunLink struct {
	ID string `json:"id"`
	// Status is the run's status now; empty when the run cannot be found.
	Status common.RunStatus `json:"status,omitempty"`
	Href   string           `json:"href"`
}

// AnswerItem is one stored answer.
type AnswerItem struct {
	N     int       `json:"n"`
	Text  string    `json:"text"`
	Actor string    `json:"actor"`
	At    time.Time `json:"at"`
}

// Item is one clarification as the list, the detail and the decisions return it.
type Item struct {
	ID          string                         `json:"id"`
	TicketRef   string                         `json:"ticketRef"`
	Stage       common.StageID                 `json:"stage,omitempty"`
	Status      common.ClarificationStatus     `json:"status"`
	Questions   []common.ClarificationQuestion `json:"questions"`
	Answers     []AnswerItem                   `json:"answers"`
	Assumptions []string                       `json:"assumptions"`
	Risk        bool                           `json:"risk"`
	RiskNote    string                         `json:"riskNote,omitempty"`
	// Blocks is every step id some question blocks, without repeats.
	Blocks    []string   `json:"blocks"`
	Run       RunLink    `json:"run"`
	Channels  []string   `json:"channels"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

func itemOf(rec Record, runStatus common.RunStatus) Item {
	it := Item{
		ID: rec.ID, TicketRef: rec.TicketRef, Stage: rec.Stage, Status: rec.Status,
		Questions: make([]common.ClarificationQuestion, 0, len(rec.Questions)),
		Answers:   make([]AnswerItem, 0, len(rec.Answers)), Assumptions: []string{}, Risk: rec.Risk,
		Blocks:   []string{},
		Run:      RunLink{ID: rec.RunID, Status: runStatus, Href: "/v1/runs/" + rec.RunID},
		Channels: append([]string{}, rec.Channels...), CreatedAt: rec.CreatedAt, ExpiresAt: rec.ExpiresAt,
	}
	for _, q := range rec.Questions {
		if q.Blocks == nil {
			q.Blocks = []string{}
		}
		it.Questions = append(it.Questions, q)
		for _, b := range q.Blocks {
			if !contains(it.Blocks, b) {
				it.Blocks = append(it.Blocks, b)
			}
		}
	}
	for _, a := range rec.Answers {
		it.Answers = append(it.Answers, AnswerItem{N: a.N, Text: a.Text, Actor: a.Actor, At: a.At})
	}
	it.Assumptions = append(it.Assumptions, rec.Assumptions...)
	if rec.Risk {
		it.RiskNote = RiskNote
	}
	return it
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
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
func window(recs []Record, offset, limit int) ([]Record, string) {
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

func unknownQuestion(msg string) *httpx.Error {
	return &httpx.Error{Status: http.StatusNotFound, Code: "unknown_question", Message: msg}
}
