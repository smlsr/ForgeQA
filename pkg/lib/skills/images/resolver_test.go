package images

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

const goDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

const fixture = `
images:
  - name: skill-go
    image: ghcr.io/forge-qa/skill-go
    tag: "1"
    digest: "` + goDigest + `"
    tools:
      - {name: go, version: "1.23.2", arg: GO_VERSION, command: 'go version'}
  - name: skill-node
    image: ghcr.io/forge-qa/skill-node
    tag: "1"
    digest: ""
  - name: skill-bad
    image: ghcr.io/forge-qa/skill-bad
    tag: "1"
    digest: "sha256:short"
tools:
  - name: go
    version: "1.23.0"
`

type warning struct {
	event  string
	fields map[string]string
}

func newResolver(t *testing.T, qaEnv string) (*Resolver, *[]warning) {
	t.Helper()
	v, err := Parse([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	var got []warning
	r := NewResolver(v, Options{
		Getenv: func(k string) string {
			if k == EnvVar {
				return qaEnv
			}
			return ""
		},
		Warn: func(event string, fields map[string]string) { got = append(got, warning{event, fields}) },
	})
	return r, &got
}

func TestSkillImages_AC2_prodRefusesImageNotInVersionsYAML(t *testing.T) {
	r, warns := newResolver(t, "prod")
	_, err := r.Resolve("ghcr.io/forge-qa/skill-unknown:1")
	if err == nil {
		t.Fatal("prod resolved an image that versions.yaml does not list")
	}
	var ue *UnpinnedError
	if !errors.As(err, &ue) || ue.Reason() != "unpinned_image" {
		t.Fatalf("err = %v, want an UnpinnedError with reason unpinned_image", err)
	}
	if !errors.Is(err, ErrUnpinned) {
		t.Errorf("errors.Is(err, ErrUnpinned) = false for %v", err)
	}
	if !strings.HasPrefix(err.Error(), "unpinned_image: ghcr.io/forge-qa/skill-unknown:1") {
		t.Errorf("error text %q does not lead with the reason and the image", err.Error())
	}
	if len(*warns) != 0 {
		t.Errorf("prod must refuse, not warn: %v", *warns)
	}
}

func TestSkillImages_AC2_devWarnsAndRunsTheReferenceAsGiven(t *testing.T) {
	r, warns := newResolver(t, "dev")
	got, err := r.Resolve("ghcr.io/forge-qa/skill-unknown:1")
	if err != nil {
		t.Fatalf("dev refused an unlisted image: %v", err)
	}
	if got != "ghcr.io/forge-qa/skill-unknown:1" {
		t.Errorf("resolved = %q, want the reference unchanged", got)
	}
	if len(*warns) != 1 || (*warns)[0].event != "unpinned_image" || (*warns)[0].fields["image"] != "ghcr.io/forge-qa/skill-unknown:1" {
		t.Errorf("warnings = %+v, want one unpinned_image naming the image", *warns)
	}
}

func TestSkillImages_AC2_strictUnlessQAEnvIsDev(t *testing.T) {
	for _, env := range []string{"", "prod", "staging", "DEV", "development"} {
		r, _ := newResolver(t, env)
		if _, err := r.Resolve("skill-node"); !errors.Is(err, ErrUnpinned) {
			t.Errorf("QA_ENV=%q: err = %v, want unpinned_image", env, err)
		}
	}
}

func TestSkillImages_AC2_prodRefusesListedImageWithoutDigest(t *testing.T) {
	r, _ := newResolver(t, "prod")
	for _, ref := range []string{"skill-node", "skill-bad", "ghcr.io/forge-qa/skill-bad:1"} {
		if _, err := r.Resolve(ref); !errors.Is(err, ErrUnpinned) {
			t.Errorf("Resolve(%q) err = %v, want unpinned_image", ref, err)
		}
	}
}

func TestSkillImages_AC2_devFallsBackToTagForUnpinnedEntry(t *testing.T) {
	r, warns := newResolver(t, "dev")
	got, err := r.Resolve("skill-node")
	if err != nil || got != "ghcr.io/forge-qa/skill-node:1" {
		t.Fatalf("Resolve = %q, %v; want the tagged reference", got, err)
	}
	if len(*warns) != 1 || !strings.Contains((*warns)[0].fields["detail"], "pin-digests") {
		t.Errorf("warnings = %+v, want the pin-digests hint", *warns)
	}
}

func TestSkillImages_AC2_pinnedImageResolvesToDigestForEveryReferenceForm(t *testing.T) {
	want := "ghcr.io/forge-qa/skill-go@" + goDigest
	for _, env := range []string{"prod", "dev"} {
		r, warns := newResolver(t, env)
		for _, ref := range []string{"skill-go", "ghcr.io/forge-qa/skill-go", "ghcr.io/forge-qa/skill-go:1", want, "  skill-go  "} {
			got, err := r.Resolve(ref)
			if err != nil || got != want {
				t.Errorf("QA_ENV=%s Resolve(%q) = %q, %v; want %q", env, ref, got, err, want)
			}
		}
		if len(*warns) != 0 {
			t.Errorf("QA_ENV=%s: pinned images must not warn: %v", env, *warns)
		}
	}
}

func TestSkillImages_AC2_emptyReferenceIsUnpinned(t *testing.T) {
	r, _ := newResolver(t, "prod")
	if _, err := r.Resolve(" "); !errors.Is(err, ErrUnpinned) {
		t.Errorf("err = %v, want unpinned_image", err)
	}
}

func TestSkillImages_AC2_zerologWarnNamesTheImage(t *testing.T) {
	var buf bytes.Buffer
	v, err := Parse([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	r := NewResolver(v, Options{
		Getenv: func(string) string { return "dev" },
		Warn:   ZerologWarn(zerolog.New(&buf)),
	})
	if _, err := r.Resolve("ghcr.io/forge-qa/other:2"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"level":"warn"`, `"event":"unpinned_image"`, `"image":"ghcr.io/forge-qa/other:2"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log line %q lacks %s", buf.String(), want)
		}
	}
}

func TestSkillImages_defaultsReadTheProcessEnvironment(t *testing.T) {
	v, err := Parse([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvVar, "prod")
	if _, err := NewResolver(v, Options{}).Resolve("skill-node"); !errors.Is(err, ErrUnpinned) {
		t.Errorf("err = %v, want unpinned_image under QA_ENV=prod", err)
	}
	t.Setenv(EnvVar, "dev")
	if _, err := NewResolver(v, Options{}).Resolve("skill-node"); err != nil {
		t.Errorf("dev with no Warn must not fail: %v", err)
	}
}

func TestSkillImages_parseRejectsMalformedDocuments(t *testing.T) {
	for name, doc := range map[string]string{
		"not yaml":      "images: [",
		"missing tag":   "images:\n  - name: a\n    image: b\n",
		"missing image": "images:\n  - name: a\n    tag: '1'\n",
		"duplicate":     "images:\n  - {name: a, image: b, tag: '1'}\n  - {name: a, image: c, tag: '1'}\n",
	} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: Parse accepted %q", name, doc)
		}
	}
}

func TestSkillImages_loadFromEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v.yaml")
	if err := os.WriteFile(path, []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := LoadFromEnv(func(k string) string {
		if k == VersionsFileEnv {
			return path
		}
		return ""
	})
	if err != nil || len(v.Images) != 3 {
		t.Fatalf("LoadFromEnv = %+v, %v", v, err)
	}
	if _, err := LoadFromEnv(func(string) string { return filepath.Join(dir, "missing.yaml") }); err == nil {
		t.Error("LoadFromEnv accepted a missing file")
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, DefaultVersionsFile), []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(VersionsFileEnv, "")
	if v, err := LoadFromEnv(nil); err != nil || len(v.Images) != 3 {
		t.Errorf("LoadFromEnv(nil) = %+v, %v; want ./versions.yaml", v, err)
	}
}
