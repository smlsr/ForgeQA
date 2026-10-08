package scout

import (
	"bufio"
	"bytes"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	composeName = regexp.MustCompile(`(?i)^(docker-)?compose([.\-][A-Za-z0-9_.\-]+)?\.ya?ml$`)
	exposeLine  = regexp.MustCompile(`(?i)^\s*EXPOSE\s+(.+)$`)
	envKey      = regexp.MustCompile(`^\s*(?:export\s+)?([A-Z][A-Z0-9_]*)\s*=`)
	migrationDs = map[string]bool{"migrations": true, "migration": true, "migrate": true, "alembic": true, "flyway": true}
	openapiBase = map[string]bool{"openapi.yaml": true, "openapi.yml": true, "openapi.json": true, "swagger.yaml": true, "swagger.yml": true, "swagger.json": true}
	apiExt      = map[string]bool{".yaml": true, ".yml": true, ".json": true}
)

const maxSniff = 50

type composeFile struct {
	Services map[string]struct {
		Image string `yaml:"image"`
		Build any    `yaml:"build"`
		Ports []any  `yaml:"ports"`
	} `yaml:"services"`
}

// detectContainers reads Dockerfiles and compose files.
func (r *repoResult) detectContainers(t *tree, tb *Tables, b *budget) {
	for _, p := range t.files {
		base := path.Base(p)
		switch {
		case base == "Dockerfile" || base == "Containerfile" || strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile"):
			r.rep.Dockerfiles = append(r.rep.Dockerfiles, r.pfx(p))
			if data, ok := t.read(b, p); ok {
				r.exposePorts(p, data)
			}
		case composeName.MatchString(base):
			r.rep.ComposeFiles = append(r.rep.ComposeFiles, r.pfx(p))
			if data, ok := t.read(b, p); ok {
				r.parseCompose(tb, p, data)
			}
		}
	}
}

// exposePorts attaches the EXPOSE ports of a Dockerfile to the unit that owns it.
func (r *repoResult) exposePorts(p string, data []byte) {
	u := r.unitOf(dirOf(p))
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if m := exposeLine.FindStringSubmatch(sc.Text()); m != nil {
			for _, port := range strings.Fields(m[1]) {
				u.ports = appendUnique(u.ports, strings.TrimSuffix(strings.TrimSuffix(port, "/tcp"), "/udp"))
			}
		}
	}
}

func (r *repoResult) parseCompose(tb *Tables, p string, data []byte) {
	var doc composeFile
	if yaml.Unmarshal(data, &doc) != nil {
		return
	}
	names := make([]string, 0, len(doc.Services))
	for n := range doc.Services {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		s := doc.Services[n]
		cs := ComposeService{Name: n, File: r.pfx(p), Image: s.Image}
		for _, raw := range s.Ports {
			if port := composePort(raw); port != "" {
				cs.Ports = append(cs.Ports, port)
			}
		}
		cs.Capabilities = tb.capabilityOf(s.Image)
		if s.Image == "" {
			cs.Capabilities = tb.capabilityOf(n)
		}
		r.rep.ComposeServices = append(r.rep.ComposeServices, cs)
		if ctx := buildContext(s.Build); ctx != "" {
			resolved := path.Clean(join(dirOf(p), ctx))
			if resolved == "." {
				resolved = ""
			}
			if u := r.unitOf(resolved); u.root == resolved {
				for _, port := range cs.Ports {
					u.ports = appendUnique(u.ports, containerPort(port))
				}
			}
		}
	}
}

func buildContext(v any) string {
	switch b := v.(type) {
	case string:
		return b
	case map[string]any:
		if s, ok := b["context"].(string); ok {
			return s
		}
	}
	return ""
}

func composePort(v any) string {
	switch p := v.(type) {
	case string:
		return strings.TrimSuffix(strings.TrimSuffix(p, "/tcp"), "/udp")
	case int:
		return fmt.Sprint(p)
	case map[string]any:
		target, published := p["target"], p["published"]
		switch {
		case target != nil && published != nil:
			return fmt.Sprintf("%v:%v", published, target)
		case target != nil:
			return fmt.Sprint(target)
		}
	}
	return ""
}

// detectContracts finds OpenAPI files, migration directories and env example files.
func (r *repoResult) detectContracts(t *tree, tb *Tables, b *budget) {
	sniffed := 0
	for _, p := range t.files {
		base := path.Base(p)
		ext := strings.ToLower(path.Ext(base))
		lower := strings.ToLower(base)
		if tb.isEnvExample(base) {
			r.rep.EnvExamples = append(r.rep.EnvExamples, r.pfx(p))
			if data, ok := t.read(b, p); ok {
				r.envKeys(data)
			}
			continue
		}
		if !apiExt[ext] {
			continue
		}
		named := openapiBase[lower] || strings.Contains(lower, ".openapi.") || strings.Contains(lower, ".swagger.")
		inDir := !named && hasSegment(p, "openapi", "api", "swagger")
		if !named && !inDir {
			continue
		}
		if inDir {
			if sniffed >= maxSniff {
				continue
			}
			sniffed++
		}
		data, ok := t.read(b, p)
		if !ok {
			continue
		}
		if !looksOpenAPI(data) {
			continue
		}
		r.rep.OpenAPIFiles = append(r.rep.OpenAPIFiles, r.pfx(p))
		r.tags = append(r.tags, openapiTags(data)...)
		if u := r.unitOf(dirOf(p)); u != nil {
			u.kinds["api"] = true
		}
	}
	for _, d := range t.dirs {
		if migrationDs[path.Base(d)] && t.hasFilesUnder(d) {
			r.rep.Migrations = append(r.rep.Migrations, r.pfx(d)+"/")
		}
	}
	sort.Strings(r.rep.Migrations)
}

func hasSegment(p string, names ...string) bool {
	for _, seg := range strings.Split(path.Dir(p), "/") {
		for _, n := range names {
			if seg == n {
				return true
			}
		}
	}
	return false
}

func looksOpenAPI(data []byte) bool {
	head := data
	if len(head) > 4096 {
		head = head[:4096]
	}
	s := string(head)
	return strings.Contains(s, "openapi:") || strings.Contains(s, `"openapi"`) || strings.Contains(s, "swagger:") || strings.Contains(s, `"swagger"`)
}

func openapiTags(data []byte) []string {
	var doc struct {
		Tags []struct {
			Name string `yaml:"name"`
		} `yaml:"tags"`
	}
	if yaml.Unmarshal(data, &doc) != nil {
		return nil
	}
	var out []string
	for _, tg := range doc.Tags {
		if n := strings.TrimSpace(tg.Name); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// envKeys records variable names from an env example. Values are never read into
// the report.
func (r *repoResult) envKeys(data []byte) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if m := envKey.FindStringSubmatch(sc.Text()); m != nil && len(r.rep.EnvKeys) < maxEnvKeys {
			r.rep.EnvKeys = appendUnique(r.rep.EnvKeys, m[1])
		}
	}
	sort.Strings(r.rep.EnvKeys)
}

// hasFilesUnder reports whether dir holds at least one listed file.
func (t *tree) hasFilesUnder(dir string) bool {
	i := sort.SearchStrings(t.files, dir+"/")
	return i < len(t.files) && strings.HasPrefix(t.files[i], dir+"/")
}

// containerPort returns the container side of a "host:container" port.
func containerPort(p string) string {
	if i := strings.LastIndex(p, ":"); i >= 0 {
		return p[i+1:]
	}
	return p
}
