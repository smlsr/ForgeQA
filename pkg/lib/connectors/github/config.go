package github

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DefaultBaseURL is the REST API root of GitHub.com.
const DefaultBaseURL = "https://api.github.com"

// CheckName is the name of the check run and the commit status context.
const CheckName = "forge-qa"

// Config is the qa_connectors.config of a github connector. It holds no secret:
// the PAT or the App private key is the row's secret_ref and the webhook secret
// is WebhookSecretRef.
type Config struct {
	BaseURL          string `json:"baseUrl,omitempty"`
	Owner            string `json:"owner"`
	Repo             string `json:"repo"`
	AppID            string `json:"appId,omitempty"`
	InstallationID   string `json:"installationId,omitempty"`
	WebhookSecretRef string `json:"webhookSecretRef,omitempty"`
}

// ParseConfig decodes and checks a connector config.
func ParseConfig(raw []byte) (Config, error) {
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return Config{}, fmt.Errorf("%w: github config: %v", ports.ErrInvalid, err)
	}
	return c.normalize()
}

func (c Config) normalize() (Config, error) {
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	if c.BaseURL == "" {
		c.BaseURL = DefaultBaseURL
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, fmt.Errorf("%w: github baseUrl must be an http(s) URL", ports.ErrInvalid)
	}
	if c.Owner == "" || c.Repo == "" {
		return Config{}, fmt.Errorf("%w: github owner and repo are required", ports.ErrInvalid)
	}
	if (c.AppID == "") != (c.InstallationID == "") {
		return Config{}, fmt.Errorf("%w: github appId and installationId go together", ports.ErrInvalid)
	}
	return c, nil
}

// UsesApp reports whether the connector authenticates as a GitHub App.
func (c Config) UsesApp() bool { return c.AppID != "" }

// graphqlURL derives the GraphQL endpoint: api.github.com/graphql on GitHub.com,
// HOST/api/graphql on GHES (whose REST root is HOST/api/v3).
func (c Config) graphqlURL() string {
	if base, ok := strings.CutSuffix(c.BaseURL, "/v3"); ok {
		return base + "/graphql"
	}
	return c.BaseURL + "/graphql"
}
