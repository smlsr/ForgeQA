package main

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type composeFile struct {
	Networks map[string]struct {
		Name string `yaml:"name"`
	} `yaml:"networks"`
	Services map[string]struct {
		Image       string         `yaml:"image"`
		Build       map[string]any `yaml:"build"`
		Healthcheck map[string]any `yaml:"healthcheck"`
		Networks    []string       `yaml:"networks"`
		DependsOn   map[string]struct {
			Condition string `yaml:"condition"`
		} `yaml:"depends_on"`
		Environment map[string]string `yaml:"environment"`
	} `yaml:"services"`
}

func loadCompose(t *testing.T) composeFile {
	t.Helper()
	var c composeFile
	raw := readFile(t, filepath.Join(repoRoot(t), "deploy", "compose", "docker-compose.yml"))
	if err := yaml.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatalf("docker-compose.yml: %v", err)
	}
	return c
}

// AC-1 needs docker to boot the stack; this checks the same stack statically.
func TestCompose_AC1_stackDeclaresEveryService(t *testing.T) {
	c := loadCompose(t)
	for _, name := range []string{"postgres", "minio", "redis", "dapr-placement", "otel-collector", "unpack-stub", "qa-api"} {
		svc, ok := c.Services[name]
		if !ok {
			t.Errorf("service %q missing", name)
			continue
		}
		if len(svc.Networks) != 1 || svc.Networks[0] != "forge-qa" {
			t.Errorf("service %q networks = %v, want [forge-qa]", name, svc.Networks)
		}
	}
	if got := c.Networks["forge-qa"].Name; got != "forge-qa" {
		t.Errorf("network name = %q, want forge-qa", got)
	}
	pg := c.Services["postgres"]
	if pg.Environment["POSTGRES_DB"] != "forgeqa" || pg.Environment["POSTGRES_USER"] != "forgeqa" {
		t.Errorf("postgres must use db and user forgeqa, got %v", pg.Environment)
	}
}

func TestCompose_AC1_qaAPIWaitsForHealthyDependencies(t *testing.T) {
	api := loadCompose(t).Services["qa-api"]
	if api.Build["dockerfile"] != "images/qa-api/Dockerfile" {
		t.Errorf("qa-api dockerfile = %v", api.Build["dockerfile"])
	}
	if api.Healthcheck == nil {
		t.Error("qa-api has no healthcheck")
	}
	for _, dep := range []string{"postgres", "minio", "redis"} {
		if api.DependsOn[dep].Condition != "service_healthy" {
			t.Errorf("qa-api must wait for %s to be healthy, got %q", dep, api.DependsOn[dep].Condition)
		}
	}
	for _, name := range []string{"postgres", "minio", "redis", "unpack-stub"} {
		if loadCompose(t).Services[name].Healthcheck == nil {
			t.Errorf("service %q has no healthcheck", name)
		}
	}
}

var composeVar = regexp.MustCompile(`\$\{([A-Z0-9_]+)[:?-]`)

// versions.yaml is the single source of image tags: compose may not pin a tag itself.
func TestCompose_AC1_imagesComeFromVersionsYAML(t *testing.T) {
	requireTool(t, "bash")
	root := repoRoot(t)
	raw := readFile(t, filepath.Join(root, "deploy", "compose", "docker-compose.yml"))

	out, err := exec.Command("bash", filepath.Join(root, "scripts", "versions-env.sh")).Output()
	if err != nil {
		t.Fatalf("versions-env.sh: %v", err)
	}
	defined := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if k, _, ok := strings.Cut(line, "="); ok {
			defined[k] = true
		}
	}
	for _, svc := range loadCompose(t).Services {
		if svc.Image != "" && !strings.HasPrefix(svc.Image, "${") {
			t.Errorf("image %q is hard-coded; use a variable from versions.yaml", svc.Image)
		}
	}
	for _, m := range composeVar.FindAllStringSubmatch(raw, -1) {
		name := m[1]
		if name == "VERSION" {
			continue
		}
		if !defined[name] {
			t.Errorf("compose references ${%s}, which versions-env.sh does not emit", name)
		}
	}
}

func TestVersionFiles_AC6_versionIsSemver(t *testing.T) {
	got := strings.TrimSpace(readFile(t, filepath.Join(repoRoot(t), "VERSION")))
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(got) {
		t.Fatalf("VERSION = %q, want MAJOR.MINOR.PATCH", got)
	}
}
