package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// PromptHash is the key Models.Reply matches on: the sha256 of the logical
// model, system prompt and messages. Prompt text is never stored.
func PromptHash(req common.ModelRequest) string {
	h := sha256.New()
	h.Write([]byte(req.Logical))
	h.Write([]byte{0})
	h.Write([]byte(req.System))
	for _, m := range req.Messages {
		h.Write([]byte{0})
		h.Write([]byte(m.Role))
		h.Write([]byte{0})
		h.Write([]byte(m.Content))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// EmbedDims is the dimension of every vector the fake returns.
const EmbedDims = 8

// Models replies by prompt hash and returns deterministic embeddings.
type Models struct {
	base
	replies map[string]common.ModelResponse
}

var _ ports.Models = (*Models)(nil)

// NewModels returns a router with no scripted replies.
func NewModels() *Models { return &Models{replies: map[string]common.ModelResponse{}} }

// Reply scripts the JSON answer for a prompt hash.
func (f *Models) Reply(promptHash, json string) *Models {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies[promptHash] = common.ModelResponse{Text: json, JSON: []byte(json)}
	return f
}

// ReplyText scripts a plain-text answer for a prompt hash.
func (f *Models) ReplyText(promptHash, text string) *Models {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies[promptHash] = common.ModelResponse{Text: text}
	return f
}

// Complete implements ports.Models. An unscripted prompt gets the text
// "fake-reply:<first 8 hash characters>", and the JSON {} when a schema is set.
func (f *Models) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	hash := PromptHash(req)
	unlock, err := f.begin("Complete", req.Logical, hash)
	if err != nil {
		return common.ModelResponse{}, err
	}
	defer unlock()
	if req.Logical == "" {
		return common.ModelResponse{}, fmt.Errorf("%w: logical model is required", ports.ErrInvalid)
	}
	if len(req.Messages) == 0 {
		return common.ModelResponse{}, fmt.Errorf("%w: at least one message is required", ports.ErrInvalid)
	}
	resp, ok := f.replies[hash]
	if !ok {
		resp = common.ModelResponse{Text: "fake-reply:" + hash[:8]}
		if req.JSONSchema != nil {
			resp.Text, resp.JSON = "{}", []byte("{}")
		}
	}
	in := len(req.System)
	for _, m := range req.Messages {
		in += len(m.Content)
	}
	resp.TokensIn, resp.TokensOut = in/4+1, len(resp.Text)/4+1
	resp.CostUsdMicros = int64(resp.TokensIn) + 3*int64(resp.TokensOut)
	resp.Model, resp.Provider = "fake-model", "fake"
	return resp, nil
}

// Embed implements ports.Models: the vector of a text is derived from its sha256.
func (f *Models) Embed(_ context.Context, logical string, texts []string) ([][]float32, error) {
	unlock, err := f.begin("Embed", logical, fmt.Sprintf("%d texts", len(texts)))
	if err != nil {
		return nil, err
	}
	defer unlock()
	if strings.TrimSpace(logical) == "" {
		return nil, fmt.Errorf("%w: logical model is required", ports.ErrInvalid)
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		sum := sha256.Sum256([]byte(t))
		v := make([]float32, EmbedDims)
		for j := range v {
			v[j] = float32(sum[j]) / 255
		}
		out[i] = v
	}
	return out, nil
}
