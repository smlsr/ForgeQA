package models

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// vertexAdapter calls Gemini on Vertex AI. The endpoint base URL is everything
// up to the model: https://<region>-aiplatform.googleapis.com/v1/projects/<p>/locations/<l>/publishers/google.
// The credential is an OAuth access token resolved from the key reference.
type vertexAdapter struct{ http *httpClient }

func newVertexAdapter(h *httpClient, _ Endpoint) Provider { return &vertexAdapter{http: h} }

// Name implements Provider.
func (*vertexAdapter) Name() string { return ProviderVertex }

func vertexRole(role string) string {
	if role == "assistant" {
		return "model"
	}
	return "user"
}

// Chat implements Provider. A schema asks for application/json and is also
// appended to the system instruction, because responseSchema accepts only a
// subset of JSON Schema.
func (v *vertexAdapter) Chat(ctx context.Context, req ChatRequest) (ChatResult, error) {
	key, err := v.http.secret(ctx)
	if err != nil {
		return ChatResult{}, err
	}
	contents := make([]map[string]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		contents = append(contents, map[string]any{
			"role":  vertexRole(m.Role),
			"parts": []map[string]string{{"text": m.Content}},
		})
	}
	gen := map[string]any{"maxOutputTokens": req.MaxTokens}
	if req.Temperature != nil {
		gen["temperature"] = *req.Temperature
	}
	if req.JSONSchema != "" {
		gen["responseMimeType"] = "application/json"
	}
	body := map[string]any{"contents": contents, "generationConfig": gen}
	if system := SchemaInstructions(req.System, req.JSONSchema); system != "" {
		body["systemInstruction"] = map[string]any{"parts": []map[string]string{{"text": system}}}
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	path := "/models/" + url.PathEscape(req.Model) + ":generateContent"
	if err := v.http.do(ctx, path, bearer(key), body, &out); err != nil {
		return ChatResult{}, err
	}
	if len(out.Candidates) == 0 {
		return ChatResult{}, fmt.Errorf("%w: vertex answered without a candidate", ErrProvider)
	}
	var text strings.Builder
	for _, p := range out.Candidates[0].Content.Parts {
		text.WriteString(p.Text)
	}
	return ChatResult{Text: text.String(), TokensIn: out.UsageMetadata.PromptTokenCount, TokensOut: out.UsageMetadata.CandidatesTokenCount}, nil
}

// Embed implements Provider through the :predict endpoint of the embedding models.
func (v *vertexAdapter) Embed(ctx context.Context, req EmbedRequest) (EmbedResult, error) {
	key, err := v.http.secret(ctx)
	if err != nil {
		return EmbedResult{}, err
	}
	instances := make([]map[string]string, len(req.Texts))
	for i, t := range req.Texts {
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
	path := "/models/" + url.PathEscape(req.Model) + ":predict"
	if err := v.http.do(ctx, path, bearer(key), map[string]any{"instances": instances}, &out); err != nil {
		return EmbedResult{}, err
	}
	if len(out.Predictions) != len(req.Texts) {
		return EmbedResult{}, fmt.Errorf("%w: vertex returned %d embeddings for %d texts", ErrProvider, len(out.Predictions), len(req.Texts))
	}
	res := EmbedResult{Vectors: make([][]float32, len(out.Predictions))}
	for i, p := range out.Predictions {
		res.Vectors[i] = p.Embeddings.Values
		res.TokensIn += p.Embeddings.Statistics.TokenCount
	}
	return res, nil
}
