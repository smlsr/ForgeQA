package models

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// OpenAI is the adapter for every OpenAI-compatible endpoint: openai itself,
// bifrost (Forge's gateway; the route model, which defaults to the logical name,
// is passed through) and azure (deployment URLs and the api-key header).
type OpenAI struct {
	name  string
	azure bool
	cfg   HTTPConfig
}

// NewOpenAI returns the openai adapter. Endpoint defaults to https://api.openai.com.
func NewOpenAI(cfg HTTPConfig) *OpenAI {
	if cfg.Endpoint == "" {
		cfg.Endpoint = "https://api.openai.com"
	}
	return &OpenAI{name: ProviderOpenAI, cfg: cfg}
}

// NewBifrost returns the bifrost adapter: OpenAI wire format against the gateway at cfg.Endpoint.
func NewBifrost(cfg HTTPConfig) *OpenAI { return &OpenAI{name: ProviderBifrost, cfg: cfg} }

// NewAzure returns the azure adapter. Endpoint is the resource URL; the route
// model is the deployment name. APIVersion defaults to 2024-06-01.
func NewAzure(cfg HTTPConfig) *OpenAI {
	if cfg.APIVersion == "" {
		cfg.APIVersion = "2024-06-01"
	}
	return &OpenAI{name: ProviderAzure, azure: true, cfg: cfg}
}

// Name implements Provider.
func (p *OpenAI) Name() string { return p.name }

// NativeJSON implements Provider: response_format json_schema.
func (p *OpenAI) NativeJSON() bool { return true }

type oaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type oaUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

func (p *OpenAI) endpoint(ctx context.Context, model, op string) (string, map[string]string, error) {
	key, err := p.cfg.key(ctx)
	if err != nil {
		return "", nil, err
	}
	header := map[string]string{}
	if p.azure {
		if key != "" {
			header["api-key"] = key
		}
		u := p.cfg.url("/openai/deployments/" + url.PathEscape(model) + "/" + op)
		return u + "?api-version=" + url.QueryEscape(p.cfg.APIVersion), header, nil
	}
	if key != "" {
		header["Authorization"] = "Bearer " + key
	}
	return p.cfg.url("/v1/" + op), header, nil
}

// Complete implements Provider.
func (p *OpenAI) Complete(ctx context.Context, rt Route, call Call) (Result, error) {
	u, header, err := p.endpoint(ctx, call.Model, "chat/completions")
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
	body := map[string]any{"messages": msgs, "temperature": call.Temperature}
	if !p.azure {
		body["model"] = call.Model
	}
	if call.MaxTokens > 0 {
		body["max_tokens"] = call.MaxTokens
	}
	switch {
	case call.Schema != "":
		body["response_format"] = map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "response", "schema": json.RawMessage(call.Schema)},
		}
	case call.JSONMode:
		body["response_format"] = map[string]any{"type": "json_object"}
	}
	var out struct {
		Choices []struct {
			Message oaMessage `json:"message"`
		} `json:"choices"`
		Usage oaUsage `json:"usage"`
	}
	if err := p.cfg.post(ctx, p.name, u, header, body, &out); err != nil {
		return Result{}, err
	}
	if len(out.Choices) == 0 {
		return Result{}, fmt.Errorf("%w: %s answered no choices", ErrProviderUnavailable, p.name)
	}
	return Result{Text: out.Choices[0].Message.Content, TokensIn: out.Usage.PromptTokens, TokensOut: out.Usage.CompletionTokens}, nil
}

// Embed implements Provider.
func (p *OpenAI) Embed(ctx context.Context, rt Route, texts []string) (EmbedResult, error) {
	u, header, err := p.endpoint(ctx, rt.Model, "embeddings")
	if err != nil {
		return EmbedResult{}, err
	}
	body := map[string]any{"input": texts}
	if !p.azure {
		body["model"] = rt.Model
	}
	var out struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage oaUsage `json:"usage"`
	}
	if err := p.cfg.post(ctx, p.name, u, header, body, &out); err != nil {
		return EmbedResult{}, err
	}
	if len(out.Data) != len(texts) {
		return EmbedResult{}, fmt.Errorf("%w: %s answered %d vectors for %d texts", ErrProviderUnavailable, p.name, len(out.Data), len(texts))
	}
	vecs := make([][]float32, len(texts))
	for i, d := range out.Data {
		vecs[i] = d.Embedding
	}
	return EmbedResult{Vectors: vecs, TokensIn: out.Usage.PromptTokens}, nil
}
