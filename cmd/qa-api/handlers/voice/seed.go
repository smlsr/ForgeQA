package voice

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultSeedFile is the voice.yaml the catalog and the artifact registry are
// seeded from when a project first enables the skill.
const DefaultSeedFile = "examples/.forge/qa/voice.yaml"

type seedDoc struct {
	E2E struct {
		Twoway struct {
			Routes    []seedRoute    `yaml:"routes"`
			Artifacts []seedArtifact `yaml:"artifacts"`
		} `yaml:"twoway"`
	} `yaml:"e2e"`
}

type seedRoute struct {
	User            string            `yaml:"user"`
	Description     string            `yaml:"description"`
	Features        []string          `yaml:"features"`
	Languages       map[string]string `yaml:"languages"`
	Vendors         map[string]string `yaml:"vendors"`
	RequiresSecrets []string          `yaml:"requiresSecrets"`
	CIEnabled       bool              `yaml:"ciEnabled"`
	LocalEnabled    bool              `yaml:"localEnabled"`
	CostClass       string            `yaml:"costClass"`
}

type seedArtifact struct {
	Source         string `yaml:"source"`
	ObjectSuffix   string `yaml:"objectSuffix"`
	Required       bool   `yaml:"required"`
	SampleRef      string `yaml:"sampleRef"`
	WellKnownPaths []struct {
		Path      string `yaml:"path"`
		ValueType string `yaml:"valueType"`
	} `yaml:"wellKnownPaths"`
}

// parseSeed reads the twoway routes and artifacts of a voice.yaml document. A
// route's dest is its twoway user, the name scenarios and route requests use.
func parseSeed(raw []byte) ([]Route, []Source, error) {
	var doc seedDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("voice: read voice.yaml: %w", err)
	}
	routes := make([]Route, 0, len(doc.E2E.Twoway.Routes))
	for _, r := range doc.E2E.Twoway.Routes {
		if r.User == "" {
			return nil, nil, errors.New("voice: voice.yaml route without a user")
		}
		route := Route{
			Dest: r.User, Features: nonNil(r.Features), Languages: primaryLanguages(r.Languages),
			Vendors: sortedValues(r.Vendors), RequiredSecrets: nonNil(r.RequiresSecrets),
			CostClass: r.CostClass, Notes: r.Description,
		}
		if route.CostClass == "" {
			route.CostClass = "medium"
		}
		if r.CIEnabled {
			route.EnabledIn = append(route.EnabledIn, "ci")
		}
		if r.LocalEnabled {
			route.EnabledIn = append(route.EnabledIn, "local")
		}
		route.EnabledIn = nonNil(route.EnabledIn)
		routes = append(routes, route)
	}
	sources := make([]Source, 0, len(doc.E2E.Twoway.Artifacts))
	for _, a := range doc.E2E.Twoway.Artifacts {
		if a.Source == "" {
			return nil, nil, errors.New("voice: voice.yaml artifact without a source")
		}
		src := Source{
			Source: a.Source, ObjectSuffix: a.ObjectSuffix, Required: a.Required, SampleKey: a.SampleRef,
			FieldMap: map[string]string{}, WellKnownPaths: []string{},
		}
		for _, p := range a.WellKnownPaths {
			src.WellKnownPaths = append(src.WellKnownPaths, p.Path)
			if p.ValueType != "" {
				src.FieldMap[p.Path] = p.ValueType
			}
		}
		sources = append(sources, src)
	}
	return routes, sources, nil
}

func primaryLanguages(in map[string]string) []string {
	out := []string{}
	for _, k := range []string{"source", "target"} {
		tag, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(in[k])), "-")
		if tag != "" && !slices.Contains(out, tag) {
			out = append(out, tag)
		}
	}
	return out
}

func sortedValues(in map[string]string) []string {
	out := []string{}
	for _, v := range in {
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return out
}

func loadSeed(path string) ([]Route, []Source, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("voice: read seed file: %w", err)
	}
	return parseSeed(raw)
}
