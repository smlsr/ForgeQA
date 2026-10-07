package models

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// openAIWire speaks the OpenAI chat-completions and embeddings wire shape. It
// serves bifrost, openai and azure, which differ only in path, credential
// header and which name goes in the model field.
type openAIWire struct {
	http *httpClient
	name string
	// chatPath and embedPath return the request path for a vendor model.
	chatPath  func(model string) string
	embedPath func(model string) string
	// auth returns the credential headers for one call.
	auth func(key string) map[string]string
	// modelField picks the value of the model field of the request body.
	modelField func(logical, model string) string
	// maxTokensField is max_tokens or max_completion_tokens.
	maxTokensField string
}

func newOpenAIAdapter(h *httpClient, ep Endpoint) Provider {
	return &openAIWire{
		http:           h,
		name:           ProviderOpenAI,
		chatPath:       func(string) string { return "/v1/chat/completions" },
		embedPath:      func(string) string { return "/v1/embeddings" },
		auth:           bearer,
		modelField:     func(_, model string) string { return model },
		maxTokensField: "max_completion_tokens",
	}
}

// newBifrostAdapter sends the logical name as the model: Bifrost maps it to a
// vendor model on its side.
func newBifrostAdapter(h *httpClient, ep Endpoint) Provider {
	return &openAIWire{
		http:           h,
		name:           ProviderBifrost,
		chatPath:       func(string) string { return "/v1/chat/completions" },
		embedPath:      func(string) string { return "/v1/embeddings" },
		auth:           bearer,
		modelField:     func(logical, _ string) string { return logical },
		maxTokensField: "max_tokens",
	}
}

const defaultAzureAPIVersion = "2024-06-01"

func newAzureAdapter(h *httpClient, ep Endpoint) Provider {
	version := ep.APIVersion
	if version == "" {
		version = defaultAzureAPIVersion
	}
	query := "?api-version=" + url.QueryEscape(version)
	return &openAIWire{
		http: h,
		name: ProviderAzure,
		chatPath: func(model string) string {
			return "/openai/deployments/" + url.PathEscape(model) + "/chat/completions" + query
		},
		embedPath: func(model string) string {
			return "/openai/deployments/" + url.PathEscape(model) + "/embeddings" + query
		},
		auth:           func(key string) map[string]string { return headerIf("api-key", key) },
		modelField:     func(_, model string) string { return model },
		maxTokensField: "max_tokens",
	}
}

func bearer(key string) map[string]string {
	if key == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + key}
}

func headerIf(name, value string) map[string]string {
	if value == "" {
		return nil
	}
	return map[string]string{name: value}
}

// Name implements Provider.
func (p *openAIWire) Name() string { return p.name }

type oaiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type oaiChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// Chat implements Provider.
func (p *openAIWire) Chat(ctx context.Context, req ChatRequest) (ChatResult, error) {
	key, err := p.http.secret(ctx)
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
	body := map[string]any{
		"model":          p.modelField(req.Logical, req.Model),
		"messages":       msgs,
		p.maxTokensField: req.MaxTokens,
		"stream":         false,
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.JSONSchema != "" {
		body["response_format"] = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "answer",
				"schema": json.RawMessage(req.JSONSchema),
				"strict": false,
			},
		}
	}
	var out oaiChatResponse
	if err := p.http.do(ctx, p.chatPath(req.Model), p.auth(key), body, &out); err != nil {
		return ChatResult{}, err
	}
	if len(out.Choices) == 0 {
		return ChatResult{}, fmt.Errorf("%w: %s answered without a choice", ErrProvider, p.name)
	}
	return ChatResult{Text: out.Choices[0].Message.Content, TokensIn: out.Usage.PromptTokens, TokensOut: out.Usage.CompletionTokens}, nil
}

// Embed implements Provider.
func (p *openAIWire) Embed(ctx context.Context, req EmbedRequest) (EmbedResult, error) {
	key, err := p.http.secret(ctx)
	if err != nil {
		return EmbedResult{}, err
	}
	body := map[string]any{"model": p.modelField(req.Logical, req.Model), "input": req.Texts}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage struct {
			PromptTokens int `json:"prompt_tokens"`
		} `json:"usage"`
	}
	if err := p.http.do(ctx, p.embedPath(req.Model), p.auth(key), body, &out); err != nil {
		return EmbedResult{}, err
	}
	vecs := make([][]float32, len(req.Texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(vecs) {
			return EmbedResult{}, fmt.Errorf("%w: %s returned an embedding index out of range", ErrProvider, p.name)
		}
		vecs[d.Index] = d.Embedding
	}
	for _, v := range vecs {
		if v == nil {
			return EmbedResult{}, fmt.Errorf("%w: %s returned fewer embeddings than texts", ErrProvider, p.name)
		}
	}
	return EmbedResult{Vectors: vecs, TokensIn: out.Usage.PromptTokens}, nil
}
