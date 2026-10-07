package models

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// Vertex is the adapter for Google Vertex AI Gemini models (generateContent
// and predict). Endpoint is the publisher base, for example
// https://us-central1-aiplatform.googleapis.com/v1/projects/P/locations/us-central1/publishers/google;
// the key is an OAuth access token resolved from KeyRef.
type Vertex struct{ cfg HTTPConfig }

// NewVertex returns the vertex adapter.
func NewVertex(cfg HTTPConfig) *Vertex { return &Vertex{cfg: cfg} }

// Name implements Provider.
func (p *Vertex) Name() string { return ProviderVertex }

// NativeJSON implements Provider. Vertex gets responseMimeType application/json
// and the schema in the system prompt: its responseSchema is an OpenAPI subset
// that rejects many valid JSON Schemas.
func (p *Vertex) NativeJSON() bool { return false }

func (p *Vertex) header(ctx context.Context) (map[string]string, error) {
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

type vxPart struct {
	Text string `json:"text"`
}

type vxContent struct {
	Role  string   `json:"role,omitempty"`
	Parts []vxPart `json:"parts"`
}

// Complete implements Provider.
func (p *Vertex) Complete(ctx context.Context, _ Route, call Call) (Result, error) {
	header, err := p.header(ctx)
	if err != nil {
		return Result{}, err
	}
	contents := make([]vxContent, 0, len(call.Messages))
	for _, m := range call.Messages {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		contents = append(contents, vxContent{Role: role, Parts: []vxPart{{Text: m.Content}}})
	}
	gen := map[string]any{"temperature": call.Temperature}
	if call.MaxTokens > 0 {
		gen["maxOutputTokens"] = call.MaxTokens
	}
	if call.JSONMode {
		gen["responseMimeType"] = "application/json"
	}
	body := map[string]any{"contents": contents, "generationConfig": gen}
	if call.System != "" {
		body["systemInstruction"] = vxContent{Parts: []vxPart{{Text: call.System}}}
	}
	var out struct {
		Candidates []struct {
			Content vxContent `json:"content"`
		} `json:"candidates"`
		Usage struct {
			Prompt     int `json:"promptTokenCount"`
			Candidates int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	u := p.cfg.url("/models/" + url.PathEscape(call.Model) + ":generateContent")
	if err := p.cfg.post(ctx, ProviderVertex, u, header, body, &out); err != nil {
		return Result{}, err
	}
	if len(out.Candidates) == 0 {
		return Result{}, fmt.Errorf("%w: vertex answered no candidates", ErrProviderUnavailable)
	}
	var text strings.Builder
	for _, part := range out.Candidates[0].Content.Parts {
		text.WriteString(part.Text)
	}
	return Result{Text: text.String(), TokensIn: out.Usage.Prompt, TokensOut: out.Usage.Candidates}, nil
}

// Embed implements Provider.
func (p *Vertex) Embed(ctx context.Context, rt Route, texts []string) (EmbedResult, error) {
	header, err := p.header(ctx)
	if err != nil {
		return EmbedResult{}, err
	}
	instances := make([]map[string]string, len(texts))
	for i, t := range texts {
		instances[i] = map[string]string{"content": t}
	}
	var out struct {
		Predictions []struct {
			Embeddings struct {
				Values     []float32 `json:"values"`
				Statistics struct {
					TokenCount int `json:"token_count"`
				} `json:"statistics"`
			} `json:"embeddings"`
		} `json:"predictions"`
	}
	u := p.cfg.url("/models/" + url.PathEscape(rt.Model) + ":predict")
	if err := p.cfg.post(ctx, ProviderVertex, u, header, map[string]any{"instances": instances}, &out); err != nil {
		return EmbedResult{}, err
	}
	if len(out.Predictions) != len(texts) {
		return EmbedResult{}, fmt.Errorf("%w: vertex answered %d vectors for %d texts", ErrProviderUnavailable, len(out.Predictions), len(texts))
	}
	res := EmbedResult{Vectors: make([][]float32, len(texts))}
	for i, pr := range out.Predictions {
		res.Vectors[i] = pr.Embeddings.Values
		res.TokensIn += pr.Embeddings.Statistics.TokenCount
	}
	return res, nil
}
