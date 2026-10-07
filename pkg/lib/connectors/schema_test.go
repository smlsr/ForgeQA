package connectors_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
)

func TestConnectors_AC3_SchemaRejectsMissingBaseURL(t *testing.T) {
	err := connectors.ValidateConfig("jira_cloud", []byte(`{"email":"a@b.test"}`))
	if !errors.Is(err, connectors.ErrInvalidConfig) || !strings.Contains(err.Error(), "baseUrl") {
		t.Fatalf("err = %v, want ErrInvalidConfig naming baseUrl", err)
	}
	if strings.Contains(err.Error(), "a@b.test") {
		t.Errorf("the message echoes a config value: %v", err)
	}
	for _, bad := range []string{`{"baseUrl":"not a url"}`, `{"baseUrl":42}`, `[]`, `not json`} {
		if err := connectors.ValidateConfig("jira_cloud", []byte(bad)); !errors.Is(err, connectors.ErrInvalidConfig) {
			t.Errorf("config %s: err = %v, want ErrInvalidConfig", bad, err)
		}
	}
}

func TestConnectors_AC5_EveryBuiltInKindHasAValidatingSchema(t *testing.T) {
	valid := map[string]string{
		"jira_cloud":    `{"baseUrl":"https://acme.atlassian.net"}`,
		"jira_dc":       `{"baseUrl":"https://jira.corp.test"}`,
		"jira_rovo_mcp": `{"baseUrl":"https://mcp.atlassian.test"}`,
		"bitbucket":     `{"workspace":"w","repo":"r"}`,
		"bitbucket_dc":  `{"baseUrl":"https://bb.corp.test","projectKey":"P","repo":"r"}`,
		"github":        `{"owner":"o","repo":"r"}`,
		"gitlab":        `{"projectPath":"g/p"}`,
		"local_fs":      `{"path":"/srv/repo"}`,
		"object_store":  `{"bucket":"b"}`,
		"model_router":  `{"baseUrl":"https://router.test"}`,
		"otel":          `{"endpoint":"collector:4317"}`,
		"slack":         `{}`,
		"teams":         `{}`,
	}
	for _, k := range (common.ConnectorKind("")).Values() {
		cfg, ok := valid[string(k)]
		if !ok {
			t.Errorf("kind %s has no sample config", k)
			continue
		}
		if err := connectors.ValidateConfig(string(k), []byte(cfg)); err != nil {
			t.Errorf("%s: valid sample rejected: %v", k, err)
		}
		if _, err := os.Stat(filepath.Join(string(k), "schema.json")); err != nil {
			t.Errorf("%s: schema file missing: %v", k, err)
		}
	}
	if err := connectors.ValidateConfig("github", []byte(`{"owner":"o"}`)); !errors.Is(err, connectors.ErrInvalidConfig) || !strings.Contains(err.Error(), "repo") {
		t.Errorf("github without repo: %v", err)
	}
	if err := connectors.ValidateConfig("local_fs", nil); !errors.Is(err, connectors.ErrInvalidConfig) {
		t.Errorf("empty config for local_fs must fail on the missing path: %v", err)
	}
}

func TestConnectors_AC5_UnknownKindsHaveNoSchema(t *testing.T) {
	for _, k := range []string{connectors.KindMockTracker, "something_new"} {
		if err := connectors.ValidateConfig(k, []byte(`{"anything":true}`)); err != nil {
			t.Errorf("%s: %v", k, err)
		}
	}
}

func TestConnectors_AC5_SchemaFilesAreOnlyUnderKindDirectories(t *testing.T) {
	kinds := map[string]bool{}
	for _, k := range (common.ConnectorKind("")).Values() {
		kinds[string(k)] = true
	}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "schema.json" && !kinds[filepath.Dir(p)] {
			t.Errorf("%s is not under a ConnectorKind directory", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
