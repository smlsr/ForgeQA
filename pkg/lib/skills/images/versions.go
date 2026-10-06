// Package images resolves skill image references to pinned digests.
//
// versions.yaml is the single source of image tags, digests and tool versions.
// A skill manifest names its sandbox image (for example
// ghcr.io/forge-qa/skill-go:1); the runtime resolves that name to
// image@sha256:... at run time and, outside QA_ENV=dev, refuses any image that
// versions.yaml does not pin (reason unpinned_image).
package images

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// VersionsFileEnv names the variable that overrides the versions.yaml path.
const VersionsFileEnv = "QA_VERSIONS_FILE"

// DefaultVersionsFile is read when VersionsFileEnv is unset.
const DefaultVersionsFile = "versions.yaml"

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Tool is one binary a smoke test runs inside an image. Command must print Version.
type Tool struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
	Arg     string `yaml:"arg"`
	Command string `yaml:"command"`
}

// Entry is one images[] row of versions.yaml.
type Entry struct {
	Name   string `yaml:"name"`
	Image  string `yaml:"image"`
	Tag    string `yaml:"tag"`
	Digest string `yaml:"digest"`
	Tools  []Tool `yaml:"tools"`
}

// Tagged returns image:tag.
func (e Entry) Tagged() string { return e.Image + ":" + e.Tag }

// Pinned reports whether the entry carries a well-formed sha256 digest.
func (e Entry) Pinned() bool { return digestPattern.MatchString(e.Digest) }

// ByDigest returns image@digest. It is only meaningful when Pinned is true.
func (e Entry) ByDigest() string { return e.Image + "@" + e.Digest }

// Versions is the images section of versions.yaml.
type Versions struct {
	Images []Entry `yaml:"images"`
}

// Parse reads the images section of a versions.yaml document.
func Parse(raw []byte) (*Versions, error) {
	var v Versions
	if err := yaml.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("parse versions.yaml: %w", err)
	}
	seen := map[string]bool{}
	for i, e := range v.Images {
		if e.Name == "" || e.Image == "" || e.Tag == "" {
			return nil, fmt.Errorf("versions.yaml images[%d] needs name, image and tag", i)
		}
		if seen[e.Name] {
			return nil, fmt.Errorf("versions.yaml lists image %q twice", e.Name)
		}
		seen[e.Name] = true
	}
	return &v, nil
}

// Load reads and parses a versions.yaml file.
func Load(path string) (*Versions, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // the path is operator configuration, not request input
	if err != nil {
		return nil, fmt.Errorf("read versions.yaml: %w", err)
	}
	return Parse(raw)
}

// LoadFromEnv loads the file named by QA_VERSIONS_FILE, or ./versions.yaml.
func LoadFromEnv(getenv func(string) string) (*Versions, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	path := strings.TrimSpace(getenv(VersionsFileEnv))
	if path == "" {
		path = DefaultVersionsFile
	}
	return Load(path)
}

// Find looks a reference up by entry name (skill-go), by image (ghcr.io/forge-qa/skill-go),
// by image:tag, or by image@digest.
func (v *Versions) Find(ref string) (Entry, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return Entry{}, false
	}
	for _, e := range v.Images {
		if ref == e.Name || ref == e.Image || ref == e.Tagged() || (e.Pinned() && ref == e.ByDigest()) {
			return e, true
		}
	}
	return Entry{}, false
}
