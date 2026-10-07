package models

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// MockReply is one canned answer of the mock provider.
type MockReply struct {
	// Text is the completion.
	Text string
	// TokensIn and TokensOut are the usage reported; zero means an estimate of
	// one token per four bytes of the prompt and of the reply.
	TokensIn  int
	TokensOut int
	// Err, when set, is returned instead of Text. Use a *StatusError to
	// exercise the retry path.
	Err error
}

// MockProvider answers from fixtures keyed by the hash of the prompt (system
// text plus messages), so a test or a seeded dev database gets the same answer
// for the same prompt. Replies registered for one key are served in order and
// the last one repeats. It records every request it receives.
type MockProvider struct {
	mu       sync.Mutex
	replies  map[string][]MockReply
	used     map[string]int
	fallback []MockReply
	fbUsed   int
	calls    []ChatRequest
	embeds   []EmbedRequest
}

// NewMockProvider returns a mock with no fixtures.
func NewMockProvider() *MockProvider {
	return &MockProvider{replies: map[string][]MockReply{}, used: map[string]int{}}
}

// PromptHash is the fixture key of a prompt: the hex SHA-256 of the system text
// and every message, each length-prefixed so two prompts never collide by
// concatenation.
func PromptHash(system string, messages []common.ModelMessage) string {
	h := sha256.New()
	write := func(s string) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	write(system)
	for _, m := range messages {
		write(m.Role)
		write(m.Content)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// On registers replies for a prompt hash.
func (m *MockProvider) On(hash string, replies ...MockReply) *MockProvider {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.replies[hash] = append([]MockReply(nil), replies...)
	m.used[hash] = 0
	return m
}

// OnPrompt registers replies for a system text and messages.
func (m *MockProvider) OnPrompt(system string, messages []common.ModelMessage, replies ...MockReply) *MockProvider {
	return m.On(PromptHash(system, messages), replies...)
}

// Default registers the replies used for a prompt that has no fixture.
func (m *MockProvider) Default(replies ...MockReply) *MockProvider {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fallback = append([]MockReply(nil), replies...)
	m.fbUsed = 0
	return m
}

// Calls returns a copy of every chat request received, in order.
func (m *MockProvider) Calls() []ChatRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]ChatRequest(nil), m.calls...)
}

// Name implements Provider.
func (*MockProvider) Name() string { return ProviderMock }

// Chat implements Provider.
func (m *MockProvider) Chat(_ context.Context, req ChatRequest) (ChatResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, req)
	hash := PromptHash(req.System, req.Messages)
	var reply MockReply
	switch queue := m.replies[hash]; {
	case len(queue) > 0:
		reply = queue[min(m.used[hash], len(queue)-1)]
		m.used[hash]++
	case len(m.fallback) > 0:
		reply = m.fallback[min(m.fbUsed, len(m.fallback)-1)]
		m.fbUsed++
	default:
		return ChatResult{}, fmt.Errorf("%w: %s", ErrNoFixture, hash)
	}
	if reply.Err != nil {
		return ChatResult{}, reply.Err
	}
	res := ChatResult{Text: reply.Text, TokensIn: reply.TokensIn, TokensOut: reply.TokensOut}
	if res.TokensIn == 0 {
		size := len(req.System)
		for _, msg := range req.Messages {
			size += len(msg.Content)
		}
		res.TokensIn = max(1, size/4)
	}
	if res.TokensOut == 0 {
		res.TokensOut = max(1, len(reply.Text)/4)
	}
	return res, nil
}

// MockEmbedDims is the dimension of the mock embeddings.
const MockEmbedDims = 8

// Embed implements Provider. Each vector is derived from the SHA-256 of its
// text, so equal texts give equal vectors.
func (m *MockProvider) Embed(_ context.Context, req EmbedRequest) (EmbedResult, error) {
	m.mu.Lock()
	m.embeds = append(m.embeds, req)
	m.mu.Unlock()
	res := EmbedResult{Vectors: make([][]float32, len(req.Texts))}
	for i, t := range req.Texts {
		sum := sha256.Sum256([]byte(t))
		vec := make([]float32, MockEmbedDims)
		for j := range vec {
			vec[j] = float32(sum[j])/255*2 - 1
		}
		res.Vectors[i] = vec
		res.TokensIn += max(1, len(strings.TrimSpace(t))/4)
	}
	return res, nil
}
