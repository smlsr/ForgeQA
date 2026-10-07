package models_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// seen is what a fake vendor endpoint received.
type seen struct {
	Path   string
	Query  string
	Header http.Header
	Body   map[string]any
}

// vendor starts a fake endpoint that records the request and answers with reply.
func vendor(t *testing.T, reply string) (*httptest.Server, *[]seen) {
	t.Helper()
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		got = append(got, seen{Path: req.URL.Path, Query: req.URL.RawQuery, Header: req.Header.Clone(), Body: body})
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func vendorRig(t *testing.T, provider, baseURL, model string, secrets bool) *rig {
	t.Helper()
	ep := models.Endpoint{BaseURL: baseURL}
	opts := []rigOption{
		withRoutes(
			models.Route{ProjectID: project, Logical: models.QAJudge, Provider: provider, Model: model, PriceInMicrosPer1k: 1000, PriceOutMicrosPer1k: 2000},
			models.Route{ProjectID: project, Logical: models.QAEmbed, Provider: provider, Model: model, PriceInMicrosPer1k: 1000},
		),
	}
	if secrets {
		ep.APIKeyRef = "store:model"
		opts = append(opts, withSecrets(fakes.NewSecretResolver().Set("store:model", "key-12345")))
	}
	opts = append(opts, withConfig(models.Config{Endpoints: map[string]models.Endpoint{provider: ep}}))
	return newRig(t, opts...)
}

func dig(t *testing.T, m map[string]any, path ...string) any {
	t.Helper()
	var cur any = m
	for _, p := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("path %v: %v is not an object in %v", path, p, m)
		}
		cur = obj[p]
	}
	return cur
}

const oaiReply = `{"choices":[{"message":{"content":"{\"verdict\":\"PASS\"}"}}],"usage":{"prompt_tokens":11,"completion_tokens":7}}`

func TestModels_AC6_OpenAIAdapter(t *testing.T) {
	srv, got := vendor(t, oaiReply)
	r := vendorRig(t, models.ProviderOpenAI, srv.URL, "gpt-4.1", true)

	resp, err := r.router.Complete(r.ctx, judgeRequest(verdictSchema))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "json", string(resp.JSON), verdictOK)
	mustEqual(t, "tokens in", resp.TokensIn, 11)
	mustEqual(t, "tokens out", resp.TokensOut, 7)
	// ceil((11*1000 + 7*2000) / 1000) = 25
	mustEqual(t, "cost", resp.CostUsdMicros, int64(25))
	mustEqual(t, "provider", resp.Provider, models.ProviderOpenAI)

	req := (*got)[0]
	mustEqual(t, "path", req.Path, "/v1/chat/completions")
	mustEqual(t, "auth", req.Header.Get("Authorization"), "Bearer key-12345")
	mustEqual(t, "model", dig(t, req.Body, "model"), any("gpt-4.1"))
	mustEqual(t, "response_format", dig(t, req.Body, "response_format", "type"), any("json_schema"))
	if dig(t, req.Body, "max_completion_tokens") == nil {
		t.Fatalf("no max_completion_tokens in %v", req.Body)
	}
	msgs := req.Body["messages"].([]any)
	mustEqual(t, "system first", msgs[0].(map[string]any)["role"], any("system"))
}

func TestModels_AC6_BifrostPassesTheLogicalNameThrough(t *testing.T) {
	srv, got := vendor(t, oaiReply)
	r := vendorRig(t, models.ProviderBifrost, srv.URL, "ignored-vendor-model", false)
	if _, err := r.router.Complete(r.ctx, judgeRequest("")); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	req := (*got)[0]
	mustEqual(t, "model is the logical name", dig(t, req.Body, "model"), any(models.QAJudge))
	mustEqual(t, "no credential without a key ref", req.Header.Get("Authorization"), "")
	if dig(t, req.Body, "max_tokens") == nil {
		t.Fatalf("bifrost uses max_tokens: %v", req.Body)
	}
}

func TestModels_AC6_AzureAdapter(t *testing.T) {
	srv, got := vendor(t, oaiReply)
	r := vendorRig(t, models.ProviderAzure, srv.URL, "gpt4-deploy", true)
	if _, err := r.router.Complete(r.ctx, judgeRequest("")); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	req := (*got)[0]
	mustEqual(t, "path", req.Path, "/openai/deployments/gpt4-deploy/chat/completions")
	mustEqual(t, "api version", req.Query, "api-version=2024-06-01")
	mustEqual(t, "api-key header", req.Header.Get("api-key"), "key-12345")
	mustEqual(t, "no bearer", req.Header.Get("Authorization"), "")
}

func TestModels_AC6_AnthropicAdapter(t *testing.T) {
	srv, got := vendor(t, `{"content":[{"type":"text","text":"{\"verdict\":\"PASS\"}"}],"usage":{"input_tokens":21,"output_tokens":5}}`)
	r := vendorRig(t, models.ProviderAnthropic, srv.URL, "claude-x", true)
	resp, err := r.router.Complete(r.ctx, judgeRequest(verdictSchema))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "json", string(resp.JSON), verdictOK)
	mustEqual(t, "tokens", resp.TokensIn+resp.TokensOut, 26)
	req := (*got)[0]
	mustEqual(t, "path", req.Path, "/v1/messages")
	mustEqual(t, "x-api-key", req.Header.Get("x-api-key"), "key-12345")
	mustEqual(t, "version", req.Header.Get("anthropic-version"), "2023-06-01")
	system, _ := req.Body["system"].(string)
	if !strings.Contains(system, "You are the judge.") || !strings.Contains(system, `"verdict"`) {
		t.Fatalf("system prompt lacks the schema instructions: %q", system)
	}
	if req.Body["response_format"] != nil {
		t.Fatalf("anthropic must not get response_format")
	}
}

func TestModels_AC6_VertexAdapter(t *testing.T) {
	srv, got := vendor(t, `{"candidates":[{"content":{"parts":[{"text":"{\"verdict\":"},{"text":"\"PASS\"}"}]}}],"usageMetadata":{"promptTokenCount":30,"candidatesTokenCount":4}}`)
	r := vendorRig(t, models.ProviderVertex, srv.URL, "gemini-2.5-pro", true)
	req := judgeRequest(verdictSchema)
	req.Messages = append(req.Messages, common.ModelMessage{Role: "assistant", Content: "earlier"})
	resp, err := r.router.Complete(r.ctx, req)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "json", string(resp.JSON), verdictOK)
	mustEqual(t, "tokens in", resp.TokensIn, 30)
	v := (*got)[0]
	mustEqual(t, "path", v.Path, "/models/gemini-2.5-pro:generateContent")
	mustEqual(t, "bearer", v.Header.Get("Authorization"), "Bearer key-12345")
	mustEqual(t, "mime type", dig(t, v.Body, "generationConfig", "responseMimeType"), any("application/json"))
	contents := v.Body["contents"].([]any)
	mustEqual(t, "assistant maps to model", contents[1].(map[string]any)["role"], any("model"))
	if dig(t, v.Body, "systemInstruction") == nil {
		t.Fatalf("no systemInstruction in %v", v.Body)
	}
}

func TestModels_AC6_OllamaAdapter(t *testing.T) {
	srv, got := vendor(t, `{"message":{"content":"{\"verdict\":\"PASS\"}"},"prompt_eval_count":9,"eval_count":3}`)
	r := vendorRig(t, models.ProviderOllama, srv.URL, "llama3.1", false)
	resp, err := r.router.Complete(r.ctx, judgeRequest(verdictSchema))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "json", string(resp.JSON), verdictOK)
	mustEqual(t, "tokens in", resp.TokensIn, 9)
	mustEqual(t, "tokens out", resp.TokensOut, 3)
	req := (*got)[0]
	mustEqual(t, "path", req.Path, "/api/chat")
	mustEqual(t, "stream off", req.Body["stream"], any(false))
	mustEqual(t, "format is the schema", dig(t, req.Body, "format", "type"), any("object"))
	mustEqual(t, "num_predict", dig(t, req.Body, "options", "num_predict"), any(float64(4096)))
}

func TestModels_AC6_EmbedAdapters(t *testing.T) {
	cases := []struct {
		provider, reply, path string
	}{
		{models.ProviderOpenAI, `{"data":[{"index":1,"embedding":[3,4]},{"index":0,"embedding":[1,2]}],"usage":{"prompt_tokens":6}}`, "/v1/embeddings"},
		{models.ProviderBifrost, `{"data":[{"index":0,"embedding":[1,2]},{"index":1,"embedding":[3,4]}],"usage":{"prompt_tokens":6}}`, "/v1/embeddings"},
		{models.ProviderAzure, `{"data":[{"index":0,"embedding":[1,2]},{"index":1,"embedding":[3,4]}],"usage":{"prompt_tokens":6}}`, "/openai/deployments/emb/embeddings"},
		{models.ProviderOllama, `{"embeddings":[[1,2],[3,4]],"prompt_eval_count":6}`, "/api/embed"},
		{models.ProviderVertex, `{"predictions":[{"embeddings":{"values":[1,2],"statistics":{"token_count":3}}},{"embeddings":{"values":[3,4],"statistics":{"token_count":3}}}]}`, "/models/emb:predict"},
	}
	for _, c := range cases {
		t.Run(c.provider, func(t *testing.T) {
			srv, got := vendor(t, c.reply)
			r := vendorRig(t, c.provider, srv.URL, "emb", false)
			vecs, err := r.router.Embed(r.ctx, models.QAEmbed, []string{"a", "b"})
			if err != nil {
				t.Fatalf("Embed: %v", err)
			}
			if len(vecs) != 2 || vecs[0][0] != 1 || vecs[1][1] != 4 {
				t.Fatalf("vectors = %v, want [[1 2] [3 4]] in text order", vecs)
			}
			mustEqual(t, "path", (*got)[0].Path, c.path)
			rows := r.ledger.Entries()
			mustEqual(t, "ledger rows", len(rows), 1)
			mustEqual(t, "tokens in", rows[0].TokensIn, 6)
			mustEqual(t, "cost (1000 micros per 1k)", rows[0].CostUsdMicros, int64(6))
		})
	}
}

func TestModels_AC6_AnthropicHasNoEmbeddings(t *testing.T) {
	srv, _ := vendor(t, `{}`)
	r := vendorRig(t, models.ProviderAnthropic, srv.URL, "claude-x", false)
	_, err := r.router.Embed(r.ctx, models.QAEmbed, []string{"a"})
	if !errors.Is(err, models.ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
	mustEqual(t, "ledger rows", len(r.ledger.Entries()), 0)
}

func TestModels_AC6_RealRetryAfterHeaderIsHonoured(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, oaiReply)
	}))
	defer srv.Close()
	r := vendorRig(t, models.ProviderOpenAI, srv.URL, "gpt", false)
	if _, err := r.router.Complete(r.ctx, judgeRequest("")); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if sleeps := r.clock.Sleeps(); len(sleeps) != 1 || sleeps[0] != 2*time.Second {
		t.Fatalf("waits = %v, want [2s]", sleeps)
	}
	mustEqual(t, "requests", calls, 2)
}

func TestModels_AC6_ServerErrorsThenSuccess(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = io.WriteString(w, oaiReply)
	}))
	defer srv.Close()
	r := vendorRig(t, models.ProviderOpenAI, srv.URL, "gpt", false)
	if _, err := r.router.Complete(r.ctx, judgeRequest("")); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	mustEqual(t, "requests", calls, 3)
	mustEqual(t, "waits", len(r.clock.Sleeps()), 2)
}

func TestModels_AC6_UnreachableProviderIsAProviderError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	r := vendorRig(t, models.ProviderOllama, url, "llama", false)
	_, err := r.router.Complete(r.ctx, judgeRequest(""))
	if !errors.Is(err, models.ErrProvider) {
		t.Fatalf("err = %v, want ErrProvider", err)
	}
	if strings.Contains(err.Error(), url) {
		t.Fatalf("the error names the endpoint url: %v", err)
	}
}

func TestModels_AC6_UnreadableAnswerIsAProviderError(t *testing.T) {
	srv, _ := vendor(t, `<html>nope</html>`)
	r := vendorRig(t, models.ProviderOpenAI, srv.URL, "gpt", false)
	if _, err := r.router.Complete(r.ctx, judgeRequest("")); !errors.Is(err, models.ErrProvider) {
		t.Fatalf("err = %v, want ErrProvider", err)
	}
	srv2, _ := vendor(t, `{"choices":[]}`)
	r2 := vendorRig(t, models.ProviderOpenAI, srv2.URL, "gpt", false)
	if _, err := r2.router.Complete(r2.ctx, judgeRequest("")); !errors.Is(err, models.ErrProvider) {
		t.Fatalf("no choice: err = %v, want ErrProvider", err)
	}
}

func TestModels_AC6_MissingEndpointAndSecretAreNotConfigured(t *testing.T) {
	r := newRig(t,
		withRoutes(models.Route{ProjectID: project, Logical: models.QAJudge, Provider: models.ProviderAzure, Model: "d"}),
	)
	if _, err := r.router.Complete(r.ctx, judgeRequest("")); !errors.Is(err, models.ErrNotConfigured) {
		t.Fatalf("azure without an endpoint: err = %v, want ErrNotConfigured", err)
	}

	srv, _ := vendor(t, oaiReply)
	noResolver := newRig(t,
		withRoutes(models.Route{ProjectID: project, Logical: models.QAJudge, Provider: models.ProviderOpenAI, Model: "g"}),
		withConfig(models.Config{Endpoints: map[string]models.Endpoint{models.ProviderOpenAI: {BaseURL: srv.URL, APIKeyRef: "store:missing"}}}),
		withSecrets(fakes.NewSecretResolver()),
	)
	if _, err := noResolver.router.Complete(noResolver.ctx, judgeRequest("")); !errors.Is(err, models.ErrNotConfigured) {
		t.Fatalf("unknown secret: err = %v, want ErrNotConfigured", err)
	}
}

func TestModels_AC6_MockFixturesAreKeyedByPromptHash(t *testing.T) {
	r := newRig(t)
	req := judgeRequest("")
	r.mock.OnPrompt(req.System, req.Messages, models.MockReply{Text: "first"}, models.MockReply{Text: "second"})
	for _, want := range []string{"first", "second", "second"} {
		resp, err := r.router.Complete(r.ctx, req)
		if err != nil {
			t.Fatalf("Complete: %v", err)
		}
		mustEqual(t, "text", resp.Text, want)
	}
	other := judgeRequest("")
	other.Messages[0].Content = "a different prompt"
	if _, err := r.router.Complete(r.ctx, other); !errors.Is(err, models.ErrNoFixture) {
		t.Fatalf("err = %v, want ErrNoFixture", err)
	}
	if models.PromptHash("a", []common.ModelMessage{{Role: "user", Content: "bc"}}) == models.PromptHash("ab", []common.ModelMessage{{Role: "user", Content: "c"}}) {
		t.Fatal("prompt hash collides by concatenation")
	}
}
