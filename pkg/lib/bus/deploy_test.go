package bus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type component struct {
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		Type     string `yaml:"type"`
		Version  string `yaml:"version"`
		Metadata []struct {
			Name  string `yaml:"name"`
			Value string `yaml:"value"`
		} `yaml:"metadata"`
	} `yaml:"spec"`
	Scopes []string `yaml:"scopes"`
}

func (c component) value(name string) (string, bool) {
	for _, m := range c.Spec.Metadata {
		if m.Name == name {
			return m.Value, true
		}
	}
	return "", false
}

func loadComponent(t *testing.T, file string) component {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "deploy", "dapr", "components", file))
	if err != nil {
		t.Fatal(err)
	}
	var c component
	if err := yaml.Unmarshal(raw, &c); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return c
}

func TestBus_AC1_DaprComponents(t *testing.T) {
	redis := loadComponent(t, "qa-bus.yaml")
	if redis.Metadata.Name != "qa-bus" || redis.Spec.Type != "pubsub.redis" {
		t.Errorf("qa-bus.yaml = %s %s", redis.Metadata.Name, redis.Spec.Type)
	}
	if v, _ := redis.value("enableTLS"); v != "false" {
		t.Errorf("enableTLS = %q, want false locally", v)
	}
	if v, _ := redis.value("consumerID"); v != "{appID}" {
		t.Errorf("consumerID = %q, want one group per app ({appID})", v)
	}
	if v, _ := redis.value("redisHost"); v != "redis:6379" {
		t.Errorf("redisHost = %q", v)
	}

	gcp := loadComponent(t, "qa-bus.gcp.yaml")
	if gcp.Metadata.Name != "qa-bus" || gcp.Spec.Type != "pubsub.gcp.pubsub" {
		t.Errorf("qa-bus.gcp.yaml = %s %s; it must replace qa-bus under the same name", gcp.Metadata.Name, gcp.Spec.Type)
	}
	if _, ok := gcp.value("projectId"); !ok {
		t.Error("qa-bus.gcp.yaml has no projectId")
	}

	state := loadComponent(t, "qa-statestore.yaml")
	if state.Metadata.Name != "qa-statestore" || state.Spec.Type != "state.redis" {
		t.Errorf("qa-statestore.yaml = %s %s", state.Metadata.Name, state.Spec.Type)
	}
	for name, c := range map[string]component{"qa-bus": redis, "qa-bus.gcp": gcp, "qa-statestore": state} {
		if !equal(c.Scopes, []string{"qa-api", "qa-worker", "qa-poller"}) {
			t.Errorf("%s scopes = %v", name, c.Scopes)
		}
	}
}

type daprCompose struct {
	Services map[string]struct {
		Image       string   `yaml:"image"`
		Command     []string `yaml:"command"`
		NetworkMode string   `yaml:"network_mode"`
		Volumes     []string `yaml:"volumes"`
	} `yaml:"services"`
}

func TestBus_AC1_ComposeSidecars(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "deploy", "compose", "dapr", "docker-compose.dapr.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var c daprCompose
	if err := yaml.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ app, port, appService string }{
		"qa-api-dapr":    {"qa-api", "8080", "qa-api"},
		"qa-worker-dapr": {"qa-worker", "8081", "qa-worker"},
		"qa-poller-dapr": {"qa-poller", "8082", "qa-poller"},
	}
	for name, w := range want {
		svc, ok := c.Services[name]
		if !ok {
			t.Errorf("sidecar %s missing", name)
			continue
		}
		cmd := strings.Join(svc.Command, " ")
		for _, flag := range []string{"--app-id=" + w.app, "--app-port=" + w.port, "--resources-path=/components"} {
			if !strings.Contains(cmd, flag) {
				t.Errorf("%s lacks %s: %s", name, flag, cmd)
			}
		}
		if svc.NetworkMode != "service:"+w.appService {
			t.Errorf("%s network_mode = %q, want the netns of %s", name, svc.NetworkMode, w.appService)
		}
		if svc.Image != "${DAPRD_IMAGE:?run scripts/versions-env.sh > deploy/compose/.env}" {
			t.Errorf("%s image = %q; tags come from versions.yaml", name, svc.Image)
		}
		var mounts []string
		for _, v := range svc.Volumes {
			mounts = append(mounts, strings.SplitN(v, ":", 2)[1])
		}
		if len(mounts) != 2 {
			t.Errorf("%s mounts = %v, want qa-bus and qa-statestore", name, mounts)
		}
	}
	for _, name := range []string{"qa-worker", "qa-poller"} {
		if _, ok := c.Services[name]; !ok {
			t.Errorf("placeholder app %s missing", name)
		}
	}

	main, err := os.ReadFile(filepath.Join(root, "deploy", "compose", "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var top struct {
		Include []struct {
			Path string `yaml:"path"`
		} `yaml:"include"`
	}
	if err := yaml.Unmarshal(main, &top); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, inc := range top.Include {
		found = found || inc.Path == "dapr/docker-compose.dapr.yml"
	}
	if !found {
		t.Errorf("docker-compose.yml include list = %v, want dapr/docker-compose.dapr.yml", top.Include)
	}
}
