package models

import (
	"context"
	"encoding/json"
	"fmt"
)

// Ollama is the adapter for a local Ollama server (/api/chat, /api/embed). It
// passes the schema as the request's format field.
type Ollama struct{ cfg HTTPConfig }

// NewOllama returns the ollama adapter. Endpoint defaults to http://localhost:11434.
func NewOllama(cfg HTTPConfig) *Ollama {
	if cfg.Endpoint == "" {
		cfg.Endpoint = "http://localhost:11434"
	}
	return &Ollama{cfg: cfg}
}

// Name implements Provider.
func (p *Ollama) Name() string { return ProviderOllama }

// NativeJSON implements Provider.
func (p *Ollama) NativeJSON() bool { return true }

func (p *Ollama) header(ctx context.Context) (map[string]string, error) {
	key, err := p.cfg.key(ctx)
	if err != nil {
		return nil, err
	}
	header := map[string]string{}
	if key != "" {
		header["Authorization"] = "Bearer " + key
	}
	return header, nil
}

// Complete implements Provider.
func (p *Ollama) Complete(ctx context.Context, _ Route, call Call) (Result, error) {
	header, err := p.header(ctx)
	if err != nil {
		return Result{}, err
	}
	msgs := make([]oaMessage, 0, len(call.Messages)+1)
	if call.System != "" {
		msgs = append(msgs, oaMessage{Role: "system", Content: call.System})
	}
	for _, m := range call.Messages {
		msgs = append(msgs, oaMessage{Role: m.Role, Content: m.Content})
	}
	opts := map[string]any{"temperature": call.Temperature}
	if call.MaxTokens > 0 {
		opts["num_predict"] = call.MaxTokens
	}
	body := map[string]any{"model": call.Model, "messages": msgs, "stream": false, "options": opts}
	switch {
	case call.Schema != "":
		body["format"] = json.RawMessage(call.Schema)
	case call.JSONMode:
		body["format"] = "json"
	}
	var out struct {
		Message         oaMessage `json:"message"`
		PromptEvalCount int       `json:"prompt_eval_count"`
		EvalCount       int       `json:"eval_count"`
	}
	if err := p.cfg.post(ctx, ProviderOllama, p.cfg.url("/api/chat"), header, body, &out); err != nil {
		return Result{}, err
	}
	return Result{Text: out.Message.Content, TokensIn: out.PromptEvalCount, TokensOut: out.EvalCount}, nil
}

// Embed implements Provider.
func (p *Ollama) Embed(ctx context.Context, rt Route, texts []string) (EmbedResult, error) {
	header, err := p.header(ctx)
	if err != nil {
		return EmbedResult{}, err
	}
	var out struct {
		Embeddings      [][]float32 `json:"embeddings"`
		PromptEvalCount int         `json:"prompt_eval_count"`
	}
	if err := p.cfg.post(ctx, ProviderOllama, p.cfg.url("/api/embed"), header, map[string]any{"model": rt.Model, "input": texts}, &out); err != nil {
		return EmbedResult{}, err
	}
	if len(out.Embeddings) != len(texts) {
		return EmbedResult{}, fmt.Errorf("%w: ollama answered %d vectors for %d texts", ErrProviderUnavailable, len(out.Embeddings), len(texts))
	}
	return EmbedResult{Vectors: out.Embeddings, TokensIn: out.PromptEvalCount}, nil
}
