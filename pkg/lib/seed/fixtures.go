package seed

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"gopkg.in/yaml.v3"
)

// EnvFixturesDir names the directory that holds fixtures/data when it is not found from the working directory.
const EnvFixturesDir = "QA_FIXTURES_DIR"

type seedFile struct {
	Tenants []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"tenants"`
	Projects []struct {
		ID       string `json:"id"`
		TenantID string `json:"tenantId"`
		Key      string `json:"key"`
		Name     string `json:"name"`
		Archived bool   `json:"archived"`
	} `json:"projects"`
}

type tokenFile struct {
	Tokens []struct {
		Token      string   `json:"token"`
		TenantID   string   `json:"tenantId"`
		Subject    string   `json:"subject"`
		Roles      []string `json:"roles"`
		ProjectIDs []string `json:"projectIds"`
		Expired    bool     `json:"expired"`
	} `json:"tokens"`
}

type runFile struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	TicketRef string `json:"ticketRef"`
	Pass      int    `json:"pass"`
	Status    string `json:"status"`
	Mode      string `json:"mode"`
	Overall   string `json:"overall"`
	Cases     []struct {
		ACID     string `json:"acId"`
		SkillKey string `json:"skillKey"`
		Status   string `json:"status"`
	} `json:"cases"`
}

type fixtures struct {
	seed   seedFile
	tokens tokenFile
	runs   []runFile
}

// FindFixturesDir returns the fixtures/data directory: explicit, then QA_FIXTURES_DIR, then the repository the source file lives in, then the working directory and its parents.
func FindFixturesDir(explicit string) (string, error) {
	var candidates []string
	if explicit != "" {
		return checkDir(explicit)
	}
	if env := os.Getenv(EnvFixturesDir); env != "" {
		return checkDir(env)
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		candidates = append(candidates, filepath.Join(filepath.Dir(file), "..", "..", "..", "fixtures", "data"))
	}
	if wd, err := os.Getwd(); err == nil {
		for dir := wd; ; dir = filepath.Dir(dir) {
			candidates = append(candidates, filepath.Join(dir, "fixtures", "data"))
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "seed-projects.json")); err == nil {
			return c, nil
		}
	}
	return "", errors.New("seed: fixtures/data/seed-projects.json not found; set " + EnvFixturesDir + " or pass a fixtures directory")
}

func checkDir(dir string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, "seed-projects.json")); err != nil {
		return "", fmt.Errorf("seed: %s has no seed-projects.json: %w", dir, err)
	}
	return dir, nil
}

func readJSON(dir, name string, into any) error {
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("seed: %s: %w", name, err)
	}
	return nil
}

func loadFixtures(dir string) (fixtures, error) {
	var f fixtures
	if err := readJSON(dir, "seed-projects.json", &f.seed); err != nil {
		return f, err
	}
	if err := readJSON(dir, "tokens.json", &f.tokens); err != nil {
		return f, err
	}
	for _, name := range []string{"run-pass.json", "run-fail-not-queued.json"} {
		var r runFile
		if err := readJSON(dir, name, &r); err != nil {
			return f, err
		}
		f.runs = append(f.runs, r)
	}
	return f, nil
}

// DefaultBasePack is the skill pack a new project gets when qa.yaml names none (FORGEQA/spec/SKILLS.md). twoway-voice-e2e is never in it.
var DefaultBasePack = []string{
	"gotest-unit", "vitest-unit", "pytest-unit", "playwright-ui", "playwright-api",
	"openapi-schemathesis", "spectral-oasdiff", "k6-perf", "axe-a11y",
	"observability-logs-metrics", "synthetic-data", "custom-verifier", "manual",
}

// BasePackFromQAYAML reads skills.basePack from a qa.yaml file. A file without the key yields DefaultBasePack.
func BasePackFromQAYAML(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	var doc struct {
		Skills struct {
			BasePack []string `yaml:"basePack"`
		} `yaml:"skills"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("seed: %s: %w", path, err)
	}
	if len(doc.Skills.BasePack) == 0 {
		return append([]string(nil), DefaultBasePack...), nil
	}
	return doc.Skills.BasePack, nil
}
