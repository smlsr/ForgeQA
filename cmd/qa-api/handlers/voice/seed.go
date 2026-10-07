package voice

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultSeedPath is the voice.yaml a project's catalog is seeded from the
// first time the twoway skill is enabled.
const DefaultSeedPath = "examples/.forge/qa/voice.yaml"

// Catalog is the route catalog and the artifact registry of a voice.yaml.
type Catalog struct {
	Routes  []Route
	Sources []ArtifactSource
}

type yamlRoute struct {
	Dest         string            `yaml:"dest"`
	User         string            `yaml:"user"`
	Description  string            `yaml:"description"`
	Features     []string          `yaml:"features"`
	Languages    map[string]string `yaml:"languages"`
	Vendors      map[string]string `yaml:"vendors"`
	RequiresSecs []string          `yaml:"requiresSecrets"`
	CIEnabled    bool              `yaml:"ciEnabled"`
	LocalEnabled bool              `yaml:"localEnabled"`
	CostClass    string            `yaml:"costClass"`
}

type yamlArtifact struct {
	Source         string          `yaml:"source"`
	ObjectSuffix   string          `yaml:"objectSuffix"`
	Required       bool            `yaml:"required"`
	FieldMap       map[string]any  `yaml:"fieldMap"`
	WellKnownPaths []WellKnownPath `yaml:"wellKnownPaths"`
	SampleRef      string          `yaml:"sampleRef"`
}

// UnmarshalYAML accepts "a.b" and {path, valueType}.
func (p *WellKnownPath) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		p.Path = n.Value
		return nil
	}
	var v struct {
		Path      string `yaml:"path"`
		ValueType string `yaml:"valueType"`
	}
	if err := n.Decode(&v); err != nil {
		return err
	}
	p.Path, p.ValueType = v.Path, v.ValueType
	return nil
}

// LoadCatalog reads e2e.twoway.routes and e2e.twoway.artifacts from a voice.yaml.
//
// A route's dest is its user (12345-deepl), not the sip: URI. Languages are the
// primary subtags of the source and target language, which is how the writer
// selects a route. A route is enabled in ci and in local when its flags say so.
func LoadCatalog(r io.Reader) (Catalog, error) {
	var doc struct {
		E2E struct {
			Twoway struct {
				Routes    []yamlRoute    `yaml:"routes"`
				Artifacts []yamlArtifact `yaml:"artifacts"`
			} `yaml:"twoway"`
		} `yaml:"e2e"`
	}
	if err := yaml.NewDecoder(r).Decode(&doc); err != nil {
		return Catalog{}, fmt.Errorf("voice: read voice.yaml: %w", err)
	}
	var c Catalog
	for _, yr := range doc.E2E.Twoway.Routes {
		dest := yr.User
		if dest == "" {
			dest = yr.Dest
		}
		if dest == "" {
			return Catalog{}, fmt.Errorf("voice: voice.yaml has a route without a user")
		}
		rt := Route{
			Dest: dest, Features: nz(yr.Features), Languages: primaryLanguages(yr.Languages),
			Vendors: vendorNames(yr.Vendors), RequiredSecrets: nz(yr.RequiresSecs), CostClass: yr.CostClass, Notes: yr.Description,
			EnabledIn: []string{},
		}
		if rt.CostClass == "" {
			rt.CostClass = "medium"
		}
		if yr.CIEnabled {
			rt.EnabledIn = append(rt.EnabledIn, "ci")
		}
		if yr.LocalEnabled {
			rt.EnabledIn = append(rt.EnabledIn, "local")
		}
		c.Routes = append(c.Routes, rt)
	}
	for _, ya := range doc.E2E.Twoway.Artifacts {
		if ya.Source == "" {
			return Catalog{}, fmt.Errorf("voice: voice.yaml has an artifact without a source")
		}
		a := ArtifactSource{
			Source: ya.Source, ObjectSuffix: ya.ObjectSuffix, Required: ya.Required, SampleKey: ya.SampleRef,
			FieldMap: map[string]string{}, WellKnownPaths: ya.WellKnownPaths,
		}
		for k, v := range ya.FieldMap {
			a.FieldMap[k] = fmt.Sprint(v)
		}
		if a.WellKnownPaths == nil {
			a.WellKnownPaths = []WellKnownPath{}
		}
		c.Sources = append(c.Sources, a)
	}
	return c, nil
}

func primaryLanguages(langs map[string]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, key := range []string{"source", "target"} {
		tag := strings.ToLower(langs[key])
		if i := strings.IndexAny(tag, "-_"); i > 0 {
			tag = tag[:i]
		}
		if tag != "" && !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	return nz(out)
}

func vendorNames(vendors map[string]string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range vendors {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

// LoadCatalogFile reads the voice.yaml at path.
func LoadCatalogFile(path string) (Catalog, error) {
	f, err := os.Open(path)
	if err != nil {
		return Catalog{}, fmt.Errorf("voice: open seed file: %w", err)
	}
	defer func() { _ = f.Close() }()
	return LoadCatalog(f)
}
