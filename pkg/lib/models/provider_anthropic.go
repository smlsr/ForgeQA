package models

import (
	"context"
	"fmt"
	"strings"
)

const anthropicVersion = "2023-06-01"

type anthropicAdapter struct{ http *httpClient }

func newAnthropicAdapter(h *httpClient, _ Endpoint) Provider { return &anthropicAdapter{http: h} }

// Name implements Provider.
func (*anthropicAdapter) Name() string { return ProviderAnthropic }

// Chat implements Provider. The Messages API has no schema mode in this
// request shape, so a schema goes into the system prompt.
func (a *anthropicAdapter) Chat(ctx context.Context, req ChatRequest) (ChatResult, error) {
	key, err := a.http.secret(ctx)
	if err != nil {
		return ChatResult{}, err
	}
	msgs := make([]map[string]string, 0, len(req.Messages))
	for _, m := range req.Messages {
		msgs = append(msgs, map[string]string{"role": m.Role, "content": m.Content})
	}
	body := map[string]any{
		"model":      req.Model,
		"max_tokens": req.MaxTokens,
		"messages":   msgs,
	}
	if system := SchemaInstructions(req.System, req.JSONSchema); system != "" {
		body["system"] = system
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	headers := map[string]string{"anthropic-version": anthropicVersion}
	if key != "" {
		headers["x-api-key"] = key
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := a.http.do(ctx, "/v1/messages", headers, body, &out); err != nil {
		return ChatResult{}, err
	}
	var text strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	if text.Len() == 0 && len(out.Content) == 0 {
		return ChatResult{}, fmt.Errorf("%w: anthropic answered without content", ErrProvider)
	}
	return ChatResult{Text: text.String(), TokensIn: out.Usage.InputTokens, TokensOut: out.Usage.OutputTokens}, nil
}

// Embed implements Provider; Anthropic has no embeddings endpoint.
func (*anthropicAdapter) Embed(context.Context, EmbedRequest) (EmbedResult, error) {
	return EmbedResult{}, fmt.Errorf("%w: anthropic has no embeddings", ErrUnsupported)
}
