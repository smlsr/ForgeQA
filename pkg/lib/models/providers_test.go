package models

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

type seen struct {
	Path   string
	Query  string
	Header http.Header
	Body   map[string]any
}

// fakeVendor answers every request with handler's (status, header, body) and
// records what it received.
type fakeVendor struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []seen
}

func newVendor(t *testing.T, handler func(n int, s seen) (int, map[string]string, string)) *fakeVendor {
	t.Helper()
	v := &fakeVendor{}
	v.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		s := seen{Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: map[string]any{}}
		_ = json.Unmarshal(raw, &s.Body)
		v.mu.Lock()
		v.reqs = append(v.reqs, s)
		n := len(v.reqs)
		v.mu.Unlock()
		status, header, body := handler(n, s)
		for k, val := range header {
			w.Header().Set(k, val)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(v.Close)
	return v
}

func (v *fakeVendor) last() seen {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.reqs[len(v.reqs)-1]
}

func (v *fakeVendor) count() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.reqs)
}

func ok(body string) func(int, seen) (int, map[string]string, string) {
	return func(int, seen) (int, map[string]string, string) { return 200, nil, body }
}

type secretMap map[string]string

func (m secretMap) Resolve(_ context.Context, ref string) (string, error) {
	if v, ok := m[ref]; ok {
		return v, nil
	}
	return "", ports.ErrNotFound
}

var apiKeys = secretMap{"store:model": "sk-test-123"}

func msgs(content string) []common.ModelMessage {
	return []common.ModelMessage{{Role: "user", Content: content}, {Role: "assistant", Content: "earlier"}, {Role: "user", Content: "again"}}
}

func TestModels_AC6_OpenAIAdapterAgainstFake(t *testing.T) {
	v := newVendor(t, ok(`{"choices":[{"message":{"role":"assistant","content":"hello"}}],"usage":{"prompt_tokens":11,"completion_tokens":7}}`))
	p := NewOpenAI(HTTPConfig{Endpoint: v.URL, KeyRef: "store:model", Secrets: apiKeys})
	res, err := p.Complete(context.Background(), Route{}, Call{Model: "gpt-x", System: "sys", Messages: msgs("hi"), MaxTokens: 50, Temperature: 0.3, JSONMode: true, Schema: `{"type":"object"}`})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "hello" || res.TokensIn != 11 || res.TokensOut != 7 {
		t.Errorf("result = %+v", res)
	}
	got := v.last()
	if got.Path != "/v1/chat/completions" || got.Header.Get("Authorization") != "Bearer sk-test-123" {
		t.Errorf("path/auth = %s / %s", got.Path, got.Header.Get("Authorization"))
	}
	if got.Body["model"] != "gpt-x" || got.Body["max_tokens"] != float64(50) || got.Body["temperature"] != 0.3 {
		t.Errorf("body = %v", got.Body)
	}
	m := got.Body["messages"].([]any)
	if len(m) != 4 || m[0].(map[string]any)["role"] != "system" {
		t.Errorf("messages = %v", m)
	}
	rf := got.Body["response_format"].(map[string]any)
	if rf["type"] != "json_schema" || rf["json_schema"].(map[string]any)["schema"].(map[string]any)["type"] != "object" {
		t.Errorf("response_format = %v", rf)
	}

	if _, err := p.Complete(context.Background(), Route{}, Call{Model: "m", Messages: msgs("x"), JSONMode: true}); err != nil {
		t.Fatal(err)
	}
	if v.last().Body["response_format"].(map[string]any)["type"] != "json_object" {
		t.Errorf("json mode without schema = %v", v.last().Body["response_format"])
	}
}

func TestModels_AC6_OpenAIEmbeddingsAgainstFake(t *testing.T) {
	v := newVendor(t, ok(`{"data":[{"embedding":[0.1,0.2]},{"embedding":[0.3,0.4]}],"usage":{"prompt_tokens":4}}`))
	p := NewOpenAI(HTTPConfig{Endpoint: v.URL})
	res, err := p.Embed(context.Background(), Route{Model: "emb"}, []string{"a", "b"})
	if err != nil || len(res.Vectors) != 2 || res.Vectors[1][0] != 0.3 || res.TokensIn != 4 {
		t.Fatalf("embed = %+v, %v", res, err)
	}
	if v.last().Path != "/v1/embeddings" || v.last().Header.Get("Authorization") != "" {
		t.Errorf("request = %s auth %q", v.last().Path, v.last().Header.Get("Authorization"))
	}
	short := newVendor(t, ok(`{"data":[{"embedding":[1]}]}`))
	if _, err := NewOpenAI(HTTPConfig{Endpoint: short.URL}).Embed(context.Background(), Route{}, []string{"a", "b"}); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("short answer = %v", err)
	}
}

func TestModels_AC6_BifrostPassesTheRouteModelThrough(t *testing.T) {
	v := newVendor(t, ok(`{"choices":[{"message":{"content":"x"}}],"usage":{}}`))
	r := newRig(t, func(o *Options, _ *rig) {
		o.Providers = map[string]Provider{ProviderBifrost: NewBifrost(HTTPConfig{Endpoint: v.URL, KeyRef: "store:model", Secrets: apiKeys})}
		o.Config = Config{Provider: ProviderBifrost}
	})
	if _, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalPlanner, Messages: msgs("x")}); err != nil {
		t.Fatal(err)
	}
	if v.last().Body["model"] != LogicalPlanner || v.last().Path != "/v1/chat/completions" {
		t.Errorf("bifrost request = %s %v", v.last().Path, v.last().Body["model"])
	}
	if v.last().Body["temperature"] != float64(0) {
		t.Errorf("planner temperature = %v, want 0", v.last().Body["temperature"])
	}
}

func TestModels_AC6_AzureAdapterAgainstFake(t *testing.T) {
	v := newVendor(t, ok(`{"choices":[{"message":{"content":"az"}}],"usage":{"prompt_tokens":1,"completion_tokens":2}}`))
	p := NewAzure(HTTPConfig{Endpoint: v.URL + "/", KeyRef: "store:model", Secrets: apiKeys})
	res, err := p.Complete(context.Background(), Route{}, Call{Model: "my deployment", Messages: msgs("x")})
	if err != nil || res.Text != "az" {
		t.Fatalf("complete = %+v, %v", res, err)
	}
	got := v.last()
	if got.Path != "/openai/deployments/my deployment/chat/completions" || got.Query != "api-version=2024-06-01" {
		t.Errorf("path %q query %q", got.Path, got.Query)
	}
	if got.Header.Get("api-key") != "sk-test-123" || got.Header.Get("Authorization") != "" {
		t.Errorf("headers = %v", got.Header)
	}
	if _, has := got.Body["model"]; has {
		t.Error("azure takes the deployment from the URL, not the body")
	}
}

func TestModels_AC6_AnthropicAdapterAgainstFake(t *testing.T) {
	v := newVendor(t, ok(`{"content":[{"type":"text","text":"foo"},{"type":"tool_use","text":"skip"},{"type":"text","text":"bar"}],"usage":{"input_tokens":9,"output_tokens":3}}`))
	p := NewAnthropic(HTTPConfig{Endpoint: v.URL, KeyRef: "store:model", Secrets: apiKeys})
	res, err := p.Complete(context.Background(), Route{}, Call{Model: "claude-x", System: "sys", Messages: msgs("hi"), Temperature: 0})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "foobar" || res.TokensIn != 9 || res.TokensOut != 3 {
		t.Errorf("result = %+v", res)
	}
	got := v.last()
	if got.Path != "/v1/messages" || got.Header.Get("x-api-key") != "sk-test-123" || got.Header.Get("anthropic-version") != "2023-06-01" {
		t.Errorf("request = %s %v", got.Path, got.Header)
	}
	if got.Body["system"] != "sys" || got.Body["max_tokens"] != float64(4096) || got.Body["model"] != "claude-x" {
		t.Errorf("body = %v", got.Body)
	}
	if _, err := p.Embed(context.Background(), Route{}, []string{"a"}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("anthropic embed = %v", err)
	}
	if p.NativeJSON() {
		t.Error("anthropic has no native schema mode")
	}
}

func TestModels_AC6_VertexAdapterAgainstFake(t *testing.T) {
	v := newVendor(t, func(_ int, s seen) (int, map[string]string, string) {
		if strings.HasSuffix(s.Path, ":predict") {
			return 200, nil, `{"predictions":[{"embeddings":{"values":[1,2,3],"statistics":{"token_count":2}}},{"embeddings":{"values":[4,5,6],"statistics":{"token_count":3}}}]}`
		}
		return 200, nil, `{"candidates":[{"content":{"parts":[{"text":"vx"},{"text":"!"}]}}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":2}}`
	})
	p := NewVertex(HTTPConfig{Endpoint: v.URL + "/v1/publishers/google", KeyRef: "store:model", Secrets: apiKeys})
	res, err := p.Complete(context.Background(), Route{}, Call{Model: "gemini-x", System: "sys", Messages: msgs("hi"), MaxTokens: 20, JSONMode: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "vx!" || res.TokensIn != 8 || res.TokensOut != 2 {
		t.Errorf("result = %+v", res)
	}
	got := v.last()
	if got.Path != "/v1/publishers/google/models/gemini-x:generateContent" || got.Header.Get("Authorization") != "Bearer sk-test-123" {
		t.Errorf("request = %s %s", got.Path, got.Header.Get("Authorization"))
	}
	contents := got.Body["contents"].([]any)
	if contents[1].(map[string]any)["role"] != "model" {
		t.Errorf("assistant turn must map to role model: %v", contents)
	}
	gen := got.Body["generationConfig"].(map[string]any)
	if gen["responseMimeType"] != "application/json" || gen["maxOutputTokens"] != float64(20) {
		t.Errorf("generationConfig = %v", gen)
	}
	if got.Body["systemInstruction"] == nil {
		t.Error("system prompt must travel as systemInstruction")
	}
	emb, err := p.Embed(context.Background(), Route{Model: "textembedding"}, []string{"a", "b"})
	if err != nil || len(emb.Vectors) != 2 || emb.TokensIn != 5 || v.last().Path != "/v1/publishers/google/models/textembedding:predict" {
		t.Errorf("embed = %+v, %v, path %s", emb, err, v.last().Path)
	}
	empty := newVendor(t, ok(`{"candidates":[]}`))
	if _, err := NewVertex(HTTPConfig{Endpoint: empty.URL}).Complete(context.Background(), Route{}, Call{Model: "m", Messages: msgs("x")}); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("no candidates = %v", err)
	}
}

func TestModels_AC6_OllamaAdapterAgainstFake(t *testing.T) {
	v := newVendor(t, func(_ int, s seen) (int, map[string]string, string) {
		if s.Path == "/api/embed" {
			return 200, nil, `{"embeddings":[[1,2],[3,4]],"prompt_eval_count":6}`
		}
		return 200, nil, `{"message":{"role":"assistant","content":"ol"},"prompt_eval_count":5,"eval_count":2}`
	})
	p := NewOllama(HTTPConfig{Endpoint: v.URL})
	res, err := p.Complete(context.Background(), Route{}, Call{Model: "llama", System: "sys", Messages: msgs("hi"), MaxTokens: 9, Schema: `{"type":"object"}`, JSONMode: true})
	if err != nil || res.Text != "ol" || res.TokensIn != 5 || res.TokensOut != 2 {
		t.Fatalf("complete = %+v, %v", res, err)
	}
	got := v.last()
	if got.Path != "/api/chat" || got.Body["stream"] != false || got.Body["format"].(map[string]any)["type"] != "object" {
		t.Errorf("request = %s %v", got.Path, got.Body)
	}
	if got.Body["options"].(map[string]any)["num_predict"] != float64(9) {
		t.Errorf("options = %v", got.Body["options"])
	}
	if _, err := p.Complete(context.Background(), Route{}, Call{Model: "llama", Messages: msgs("x"), JSONMode: true}); err != nil || v.last().Body["format"] != "json" {
		t.Errorf("json mode = %v %v", err, v.last().Body["format"])
	}
	emb, err := p.Embed(context.Background(), Route{Model: "nomic"}, []string{"a", "b"})
	if err != nil || len(emb.Vectors) != 2 || emb.TokensIn != 6 {
		t.Errorf("embed = %+v, %v", emb, err)
	}
}

func TestModels_AC6_HTTPFailuresMapToTypedErrorsWithoutLeakingTheBody(t *testing.T) {
	const echo = "PROMPT-SECRET-XYZ"
	for status, want := range map[int]error{500: ErrProviderUnavailable, 503: ErrProviderUnavailable, 400: ErrProviderRejected, 401: ErrProviderRejected, 429: ErrRateLimited} {
		v := newVendor(t, func(int, seen) (int, map[string]string, string) {
			return status, map[string]string{"Retry-After": "7"}, `{"error":"` + echo + `"}`
		})
		_, err := NewOpenAI(HTTPConfig{Endpoint: v.URL}).Complete(context.Background(), Route{}, Call{Model: "m", Messages: msgs("x")})
		if !errors.Is(err, want) {
			t.Errorf("status %d: err = %v, want %v", status, err, want)
		}
		if err != nil && strings.Contains(err.Error(), echo) {
			t.Errorf("status %d: error carries the response body: %v", status, err)
		}
		var rl *rateLimitError
		if status == 429 && (!errors.As(err, &rl) || rl.after != 7*time.Second) {
			t.Errorf("429 Retry-After = %v", err)
		}
	}
	garbled := newVendor(t, ok(`<html>`))
	if _, err := NewOpenAI(HTTPConfig{Endpoint: garbled.URL}).Complete(context.Background(), Route{}, Call{Model: "m", Messages: msgs("x")}); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("garbled body = %v", err)
	}
	dead := newVendor(t, ok(`{}`))
	url := dead.URL
	dead.Close()
	if _, err := NewOpenAI(HTTPConfig{Endpoint: url}).Complete(context.Background(), Route{}, Call{Model: "m", Messages: msgs("x")}); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("connection refused = %v", err)
	}
}

func TestModels_AC4_RouterRetriesA429FromARealAdapterHonouringRetryAfter(t *testing.T) {
	v := newVendor(t, func(n int, _ seen) (int, map[string]string, string) {
		if n == 1 {
			return 429, map[string]string{"Retry-After": "2"}, `{}`
		}
		return 200, nil, `{"choices":[{"message":{"content":"done"}}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`
	})
	r := newRig(t, func(o *Options, rr *rig) {
		o.Providers = map[string]Provider{ProviderOpenAI: NewOpenAI(HTTPConfig{Endpoint: v.URL})}
		rr.routes.Put(Route{ProjectID: testProject, Logical: LogicalAuthor, Provider: ProviderOpenAI, Model: "gpt-x"})
	})
	resp, err := r.router.Complete(r.ctx(), common.ModelRequest{Logical: LogicalAuthor, RunID: testRun, Messages: msgs("x")})
	if err != nil || resp.Text != "done" {
		t.Fatalf("resp = %+v, %v", resp, err)
	}
	if s := r.clock.Sleeps(); len(s) != 1 || s[0] != 2*time.Second {
		t.Errorf("sleeps = %v", s)
	}
	if v.count() != 2 {
		t.Errorf("vendor requests = %d", v.count())
	}

	down := newVendor(t, func(int, seen) (int, map[string]string, string) { return 503, nil, `{}` })
	r2 := newRig(t, func(o *Options, rr *rig) {
		o.Providers = map[string]Provider{ProviderOpenAI: NewOpenAI(HTTPConfig{Endpoint: down.URL})}
		rr.routes.Put(Route{ProjectID: testProject, Logical: LogicalAuthor, Provider: ProviderOpenAI, Model: "gpt-x"})
	})
	if _, err := r2.router.Complete(r2.ctx(), common.ModelRequest{Logical: LogicalAuthor, Messages: msgs("x")}); !errors.Is(err, ErrProviderUnavailable) || down.count() != 3 {
		t.Errorf("503 = %v after %d requests, want ErrProviderUnavailable after 3", err, down.count())
	}
	rej := newVendor(t, func(int, seen) (int, map[string]string, string) { return 400, nil, `{}` })
	r3 := newRig(t, func(o *Options, rr *rig) {
		o.Providers = map[string]Provider{ProviderOpenAI: NewOpenAI(HTTPConfig{Endpoint: rej.URL})}
		rr.routes.Put(Route{ProjectID: testProject, Logical: LogicalAuthor, Provider: ProviderOpenAI, Model: "gpt-x"})
	})
	if _, err := r3.router.Complete(r3.ctx(), common.ModelRequest{Logical: LogicalAuthor, Messages: msgs("x")}); !errors.Is(err, ErrProviderRejected) || rej.count() != 1 {
		t.Errorf("400 = %v after %d requests, want one", err, rej.count())
	}
}

func TestModels_AC6_NativeSchemaModeSendsTheSchemaToProvidersThatEnforceIt(t *testing.T) {
	v := newVendor(t, ok(`{"choices":[{"message":{"content":"{\"verdict\":\"PASS\"}"}}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`))
	r := newRig(t, func(o *Options, rr *rig) {
		o.Providers = map[string]Provider{ProviderOpenAI: NewOpenAI(HTTPConfig{Endpoint: v.URL})}
		rr.routes.Put(Route{ProjectID: testProject, Logical: LogicalJudge, Provider: ProviderOpenAI, Model: "gpt-x"})
	})
	req := judgeRequest()
	resp, err := r.router.Complete(r.ctx(), req)
	if err != nil || string(resp.JSON) != `{"verdict":"PASS"}` {
		t.Fatalf("resp = %+v, %v", resp, err)
	}
	if v.last().Body["response_format"].(map[string]any)["type"] != "json_schema" {
		t.Errorf("response_format = %v", v.last().Body["response_format"])
	}
	for _, m := range v.last().Body["messages"].([]any) {
		if strings.Contains(m.(map[string]any)["content"].(string), "JSON Schema") {
			t.Error("native mode must not also append schema instructions")
		}
	}
}

func TestModels_AC6_APIKeyResolution(t *testing.T) {
	v := newVendor(t, ok(`{"choices":[{"message":{"content":"x"}}],"usage":{}}`))
	call := Call{Model: "m", Messages: msgs("x")}
	if _, err := NewOpenAI(HTTPConfig{Endpoint: v.URL, KeyRef: "store:model"}).Complete(context.Background(), Route{}, call); err == nil {
		t.Error("a key ref with no resolver must fail")
	}
	if _, err := NewOpenAI(HTTPConfig{Endpoint: v.URL, KeyRef: "store:missing", Secrets: apiKeys}).Complete(context.Background(), Route{}, call); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown ref = %v", err)
	}
	if v.count() != 0 {
		t.Errorf("no request may be sent without a key: %d", v.count())
	}
}

func TestModels_AC6_ConfigFromEnvAndDefaultProviders(t *testing.T) {
	env := map[string]string{
		EnvProvider: "bifrost", EnvEndpoint: "http://bifrost:8080", EnvAPIKeyRef: "store:model",
		EnvRunBudgetMicros: "5000000", EnvDebugDump: "/tmp/d", "QA_ENV": "dev",
	}
	c := ConfigFromEnv(func(k string) string { return env[k] })
	if c.Provider != "bifrost" || c.Endpoint != "http://bifrost:8080" || c.RunBudgetMicros != 5_000_000 || c.DebugDumpDir != "/tmp/d" || c.Env != "dev" {
		t.Errorf("config = %+v", c)
	}
	if d := ConfigFromEnv(func(string) string { return "" }); d.RunBudgetMicros != DefaultRunBudgetMicros || d.Provider != "" {
		t.Errorf("defaults = %+v", d)
	}
	if d := ConfigFromEnv(func(k string) string {
		if k == EnvRunBudgetMicros {
			return "oops"
		}
		return ""
	}); d.RunBudgetMicros != DefaultRunBudgetMicros {
		t.Errorf("bad budget = %d", d.RunBudgetMicros)
	}
	provs := DefaultProviders(c, nil, nil, clock.Real{})
	for _, name := range Providers {
		p, ok := provs[name]
		if !ok || p.Name() != name {
			t.Errorf("provider %s = %v", name, p)
		}
	}
}

func TestModels_AC6_PromptHashMatchesTheFakeModelsPort(t *testing.T) {
	req := common.ModelRequest{Logical: LogicalJudge, System: "s", Messages: msgs("m")}
	again := common.ModelRequest{Logical: LogicalJudge, System: "s", Messages: msgs("m")}
	if PromptHash(req) != PromptHash(again) || PromptHash(req) == PromptHash(common.ModelRequest{Logical: LogicalJudge, System: "s", Messages: msgs("n")}) {
		t.Error("PromptHash must be stable and sensitive to the messages")
	}
	if PromptHash(req) != fakes.PromptHash(req) {
		t.Error("PromptHash must equal fakes.PromptHash so fixtures work against both")
	}
	if len(PromptHash(req)) != 64 {
		t.Errorf("hash = %s", PromptHash(req))
	}
}
