package models

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"sync"
)

// MockReply is one scripted answer of the mock provider. Zero token counts are
// estimated from the text length.
type MockReply struct {
	Text      string
	TokensIn  int
	TokensOut int
	// Err, when set, is returned instead of a result.
	Err error
}

// MockDims is the dimension of every vector the mock returns.
const MockDims = 8

// Mock is the provider that tests and dev routes use. Fixtures are keyed by
// PromptHash; the Nth call of one Complete (Call.Attempt) takes the Nth reply
// of the fixture, and the last reply repeats. A prompt with no fixture gets the
// default reply: "{}" in JSON mode, "ok" otherwise.
type Mock struct {
	mu       sync.Mutex
	fixtures map[string][]MockReply
	calls    []Call
}

var _ Provider = (*Mock)(nil)

// NewMock returns a mock with no fixtures.
func NewMock() *Mock { return &Mock{fixtures: map[string][]MockReply{}} }

// On scripts the replies for a prompt hash.
func (m *Mock) On(promptHash string, replies ...MockReply) *Mock {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fixtures[promptHash] = replies
	return m
}

// Calls returns a copy of every call the mock received, in order.
func (m *Mock) Calls() []Call {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Call(nil), m.calls...)
}

// Name implements Provider.
func (m *Mock) Name() string { return ProviderMock }

// NativeJSON implements Provider: the router appends the schema to the system prompt.
func (m *Mock) NativeJSON() bool { return false }

// Complete implements Provider.
func (m *Mock) Complete(ctx context.Context, _ Route, call Call) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	m.mu.Lock()
	m.calls = append(m.calls, call)
	replies := m.fixtures[call.PromptHash]
	m.mu.Unlock()

	var reply MockReply
	switch {
	case len(replies) > 0:
		reply = replies[min(max(call.Attempt, 1), len(replies))-1]
	case call.JSONMode:
		reply = MockReply{Text: "{}"}
	default:
		reply = MockReply{Text: "ok"}
	}
	if reply.Err != nil {
		return Result{}, reply.Err
	}
	res := Result{Text: reply.Text, TokensIn: reply.TokensIn, TokensOut: reply.TokensOut}
	if res.TokensIn == 0 {
		n := len(call.System)
		for _, msg := range call.Messages {
			n += len(msg.Content)
		}
		res.TokensIn = n/4 + 1
	}
	if res.TokensOut == 0 {
		res.TokensOut = len(reply.Text)/4 + 1
	}
	return res, nil
}

// Embed implements Provider with deterministic vectors derived from sha256.
func (m *Mock) Embed(ctx context.Context, _ Route, texts []string) (EmbedResult, error) {
	if err := ctx.Err(); err != nil {
		return EmbedResult{}, err
	}
	res := EmbedResult{Vectors: make([][]float32, len(texts))}
	for i, t := range texts {
		sum := sha256.Sum256([]byte(t))
		vec := make([]float32, MockDims)
		for d := range vec {
			vec[d] = float32(binary.BigEndian.Uint32(sum[d*4:])) / math.MaxUint32
		}
		res.Vectors[i] = vec
		res.TokensIn += len(t)/4 + 1
	}
	return res, nil
}
