package models

import (
	"context"
	"fmt"
	"strings"
)

// Anthropic is the adapter for the Anthropic Messages API. It has no native
// schema mode, so the router puts the schema in the system prompt. It does not
// serve embeddings.
type Anthropic struct{ cfg HTTPConfig }

// NewAnthropic returns the anthropic adapter. Endpoint defaults to
// https://api.anthropic.com and APIVersion to 2023-06-01.
func NewAnthropic(cfg HTTPConfig) *Anthropic {
	if cfg.Endpoint == "" {
		cfg.Endpoint = "https://api.anthropic.com"
	}
	if cfg.APIVersion == "" {
		cfg.APIVersion = "2023-06-01"
	}
	return &Anthropic{cfg: cfg}
}

// Name implements Provider.
func (p *Anthropic) Name() string { return ProviderAnthropic }

// NativeJSON implements Provider.
func (p *Anthropic) NativeJSON() bool { return false }

// Complete implements Provider.
func (p *Anthropic) Complete(ctx context.Context, _ Route, call Call) (Result, error) {
	key, err := p.cfg.key(ctx)
	if err != nil {
		return Result{}, err
	}
	header := map[string]string{"anthropic-version": p.cfg.APIVersion}
	if key != "" {
		header["x-api-key"] = key
	}
	maxTokens := call.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	body := map[string]any{
		"model": call.Model, "max_tokens": maxTokens, "temperature": call.Temperature,
		"messages": call.Messages,
	}
	if call.System != "" {
		body["system"] = call.System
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
	if err := p.cfg.post(ctx, ProviderAnthropic, p.cfg.url("/v1/messages"), header, body, &out); err != nil {
		return Result{}, err
	}
	var text strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	return Result{Text: text.String(), TokensIn: out.Usage.InputTokens, TokensOut: out.Usage.OutputTokens}, nil
}

// Embed implements Provider.
func (p *Anthropic) Embed(context.Context, Route, []string) (EmbedResult, error) {
	return EmbedResult{}, fmt.Errorf("%w: anthropic has no embeddings", ErrUnsupported)
}
