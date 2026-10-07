package models

import (
	"context"
	"encoding/json"
	"fmt"
)

type ollamaAdapter struct{ http *httpClient }

func newOllamaAdapter(h *httpClient, _ Endpoint) Provider { return &ollamaAdapter{http: h} }

// Name implements Provider.
func (*ollamaAdapter) Name() string { return ProviderOllama }

// Chat implements Provider. Ollama takes the schema in the format field.
func (o *ollamaAdapter) Chat(ctx context.Context, req ChatRequest) (ChatResult, error) {
	key, err := o.http.secret(ctx)
	if err != nil {
		return ChatResult{}, err
	}
	msgs := make([]oaiMessage, 0, len(req.Messages)+1)
	if req.System != "" {
		msgs = append(msgs, oaiMessage{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		msgs = append(msgs, oaiMessage{Role: m.Role, Content: m.Content})
	}
	options := map[string]any{"num_predict": req.MaxTokens}
	if req.Temperature != nil {
		options["temperature"] = *req.Temperature
	}
	body := map[string]any{"model": req.Model, "messages": msgs, "stream": false, "options": options}
	if req.JSONSchema != "" {
		body["format"] = json.RawMessage(req.JSONSchema)
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		PromptEvalCount int `json:"prompt_eval_count"`
		EvalCount       int `json:"eval_count"`
	}
	if err := o.http.do(ctx, "/api/chat", bearer(key), body, &out); err != nil {
		return ChatResult{}, err
	}
	return ChatResult{Text: out.Message.Content, TokensIn: out.PromptEvalCount, TokensOut: out.EvalCount}, nil
}

// Embed implements Provider.
func (o *ollamaAdapter) Embed(ctx context.Context, req EmbedRequest) (EmbedResult, error) {
	key, err := o.http.secret(ctx)
	if err != nil {
		return EmbedResult{}, err
	}
	var out struct {
		Embeddings      [][]float32 `json:"embeddings"`
		PromptEvalCount int         `json:"prompt_eval_count"`
	}
	if err := o.http.do(ctx, "/api/embed", bearer(key), map[string]any{"model": req.Model, "input": req.Texts}, &out); err != nil {
		return EmbedResult{}, err
	}
	if len(out.Embeddings) != len(req.Texts) {
		return EmbedResult{}, fmt.Errorf("%w: ollama returned %d embeddings for %d texts", ErrProvider, len(out.Embeddings), len(req.Texts))
	}
	return EmbedResult{Vectors: out.Embeddings, TokensIn: out.PromptEvalCount}, nil
}
