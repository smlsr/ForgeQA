package vault_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/vault"
)

func TestVault_AC5_GCPSMHTTPReadsTheAccessEndpoint(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		if strings.Contains(r.URL.Path, "missing") {
			http.NotFound(w, r)
			return
		}
		if strings.Contains(r.URL.Path, "broken") {
			http.Error(w, "boom body-must-not-leak", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"name":"x","payload":{"data":"` + base64.StdEncoding.EncodeToString([]byte("gcp-http-value")) + `"}}`))
	}))
	defer srv.Close()
	c := &vault.GCPSMHTTP{BaseURL: srv.URL, Token: vault.StaticToken("tok-gcp")}
	ctx := context.Background()

	got, err := c.Access(ctx, "projects/p1/secrets/jira/versions/latest")
	if err != nil || got != "gcp-http-value" {
		t.Fatalf("Access = %q, %v", got, err)
	}
	if gotPath != "/v1/projects/p1/secrets/jira/versions/latest:access" || gotAuth != "Bearer tok-gcp" {
		t.Fatalf("request path %q auth %q", gotPath, gotAuth)
	}
	if _, err := c.Access(ctx, "projects/p1/secrets/missing/versions/1"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("404 = %v, want ErrNotFound", err)
	}
	_, err = c.Access(ctx, "projects/p1/secrets/broken/versions/1")
	if err == nil || strings.Contains(err.Error(), "body-must-not-leak") || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("502 error = %v; it must not repeat the body or the URL", err)
	}
	if _, err := c.Access(ctx, "../../etc/passwd"); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("bad resource = %v, want ErrInvalid", err)
	}
	if _, err := (&vault.GCPSMHTTP{BaseURL: srv.URL}).Access(ctx, "projects/p1/secrets/jira/versions/1"); err == nil {
		t.Fatal("Access without a token source succeeded")
	}
}

func TestVault_AC5_GCPSMHTTPRejectsMalformedAnswers(t *testing.T) {
	for name, body := range map[string]string{"not json": `nope`, "bad base64": `{"payload":{"data":"!!!"}}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		c := &vault.GCPSMHTTP{BaseURL: srv.URL, Token: vault.StaticToken("t")}
		if _, err := c.Access(context.Background(), "projects/p/secrets/s/versions/1"); err == nil {
			t.Errorf("%s: Access succeeded", name)
		}
		srv.Close()
	}
	down := httptest.NewServer(http.NotFoundHandler())
	url := down.URL
	down.Close()
	c := &vault.GCPSMHTTP{BaseURL: url, Token: vault.StaticToken("t")}
	_, err := c.Access(context.Background(), "projects/p/secrets/s/versions/1")
	if err == nil || strings.Contains(err.Error(), url) {
		t.Fatalf("unreachable backend error = %v", err)
	}
	failTok := &vault.GCPSMHTTP{BaseURL: url, Token: func(context.Context) (string, error) { return "", errors.New("no creds") }}
	if _, err := failTok.Access(context.Background(), "projects/p/secrets/s/versions/1"); err == nil {
		t.Fatal("token failure was swallowed")
	}
}

func TestVault_AC5_MetadataTokenReadsTheDefaultServiceAccount(t *testing.T) {
	var flavor, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flavor, path = r.Header.Get("Metadata-Flavor"), r.URL.Path
		_, _ = w.Write([]byte(`{"access_token":"ya29.metadata","expires_in":3599}`))
	}))
	defer srv.Close()
	tok, err := vault.MetadataToken(nil, srv.URL)(context.Background())
	if err != nil || tok != "ya29.metadata" {
		t.Fatalf("token = %q, %v", tok, err)
	}
	if flavor != "Google" || path != "/computeMetadata/v1/instance/service-accounts/default/token" {
		t.Fatalf("flavor %q path %q", flavor, path)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) }))
	defer bad.Close()
	if _, err := vault.MetadataToken(nil, bad.URL)(context.Background()); err == nil {
		t.Fatal("empty token accepted")
	}
	down := httptest.NewServer(http.NotFoundHandler())
	defer down.Close()
	if _, err := vault.MetadataToken(nil, down.URL)(context.Background()); err == nil {
		t.Fatal("404 accepted")
	}
}

func TestVault_AC5_KVHTTPReadsAKV2Secret(t *testing.T) {
	var gotPath, gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotToken = r.URL.EscapedPath(), r.Header.Get("X-Vault-Token")
		switch {
		case strings.HasSuffix(gotPath, "/gone"):
			http.NotFound(w, r)
		case strings.HasSuffix(gotPath, "/denied"):
			http.Error(w, "permission denied body-must-not-leak", http.StatusForbidden)
		default:
			_, _ = w.Write([]byte(`{"data":{"data":{"token":"kv-http-value","count":3},"metadata":{"version":2}}}`))
		}
	}))
	defer srv.Close()
	c := &vault.KVHTTP{Addr: srv.URL + "/", Token: vault.StaticToken("hvs-test")}
	ctx := context.Background()

	got, err := c.Read(ctx, "secret/forge-qa/jira", "token")
	if err != nil || got != "kv-http-value" {
		t.Fatalf("Read = %q, %v", got, err)
	}
	if gotPath != "/v1/secret/data/forge-qa/jira" || gotToken != "hvs-test" {
		t.Fatalf("path %q token %q", gotPath, gotToken)
	}
	if _, err := c.Read(ctx, "secret/forge-qa/jira", "nokey"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing key = %v", err)
	}
	if _, err := c.Read(ctx, "secret/forge-qa/jira", "count"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("non-string key = %v", err)
	}
	if _, err := c.Read(ctx, "secret/forge-qa/gone", "token"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("404 = %v", err)
	}
	_, err = c.Read(ctx, "secret/forge-qa/denied", "token")
	if err == nil || strings.Contains(err.Error(), "body-must-not-leak") {
		t.Fatalf("403 error = %v", err)
	}
	for _, p := range []string{"secret", "secret/../x", "/"} {
		if _, err := c.Read(ctx, p, "k"); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Read(%q) = %v, want ErrInvalid", p, err)
		}
	}
	if _, err := c.Read(ctx, "secret/a", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty key = %v", err)
	}
	if _, err := (&vault.KVHTTP{}).Read(ctx, "secret/a", "k"); err == nil {
		t.Error("unconfigured client succeeded")
	}
}

func TestVault_AC5_VaultResolvesThroughTheHTTPClients(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/secret/data/") {
			_, _ = w.Write([]byte(`{"data":{"data":{"token":"wired-kv-value"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"payload":{"data":"` + base64.StdEncoding.EncodeToString([]byte("wired-gcp-value")) + `"}}`))
	}))
	defer srv.Close()
	r := newRig(t, func(c *vault.Config) {
		c.GCPSM = &vault.GCPSMHTTP{BaseURL: srv.URL, Token: vault.StaticToken("t")}
		c.KV = &vault.KVHTTP{Addr: srv.URL, Token: vault.StaticToken("t")}
	})
	if got, err := r.v.Resolve(r.ctx, "gcpsm:projects/p/secrets/s/versions/latest"); err != nil || got != "wired-gcp-value" {
		t.Fatalf("gcpsm = %q, %v", got, err)
	}
	if got, err := r.v.Resolve(r.ctx, "vault:secret/forge-qa/jira#token"); err != nil || got != "wired-kv-value" {
		t.Fatalf("vault = %q, %v", got, err)
	}
}
