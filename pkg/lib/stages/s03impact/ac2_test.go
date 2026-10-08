package s03impact

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func fixture(name string) string { return filepath.Join(repoRoot, "fixtures", "qa", name) }

func editFile(t *testing.T, dir, rel, from, to string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), from) {
		t.Fatalf("%s does not contain %q", rel, from)
	}
	writeFile(t, dir, rel, strings.Replace(string(data), from, to, 1))
}

func TestS03_AC2_webAppSharedComponent(t *testing.T) {
	dir := newRepo(t, fixture("web-app"), "change/panel", func(dir string) {
		editFile(t, dir, "src/components/Panel.jsx", "<h1 id={`${title}-h`}>{title}</h1>", "<h2 id={`${title}-h`}>{title}</h2>")
	})
	e := newEnv("change/panel")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})

	if want := []string{"/", "/orders", "/settings"}; !equalStrings(out.Impact.UIRoutes, want) {
		t.Errorf("uiRoutes = %v, want every route that imports Panel: %v", out.Impact.UIRoutes, want)
	}
	if len(out.Impact.VoiceSurfaces) != 0 {
		t.Errorf("voiceSurfaces = %v, want none", out.Impact.VoiceSurfaces)
	}
	if !contains(out.Impact.Files, "src/components/Panel.jsx", "src/pages/Home.jsx", "src/pages/Orders.jsx", "src/pages/Settings.jsx") {
		t.Errorf("files = %v", out.Impact.Files)
	}
	if !contains(out.Impact.Symbols, "Panel", "Home", "Orders", "Settings") {
		t.Errorf("symbols = %v: the component and the pages that render it", out.Impact.Symbols)
	}
}

func TestS03_AC2_aRouteIsListedOnlyWhenItsPageIsImpacted(t *testing.T) {
	dir := newRepo(t, fixture("web-app"), "change/orders", func(dir string) {
		editFile(t, dir, "src/pages/Orders.jsx", "<Panel", "<Panel data-changed=\"1\"")
	})
	e := newEnv("change/orders")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if !equalStrings(out.Impact.UIRoutes, []string{"/orders"}) {
		t.Errorf("uiRoutes = %v, want [/orders]", out.Impact.UIRoutes)
	}
}

func TestS03_AC2_voiceSurfacesComeFromConfiguredPaths(t *testing.T) {
	dir := newRepo(t, fixture("web-app"), "change/panel", func(dir string) {
		editFile(t, dir, "src/components/Panel.jsx", "<h1 id={`${title}-h`}>{title}</h1>", "<h2 id={`${title}-h`}>{title}</h2>")
	})
	e := newEnv("change/panel")
	e.project = &common.ProjectConfig{Voice: &common.VoiceConfig{Paths: []string{"src/pages/Home.jsx", "src/voice/**"}}}
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if !equalStrings(out.Impact.VoiceSurfaces, []string{"src/pages/Home.jsx"}) {
		t.Errorf("voiceSurfaces = %v, want [src/pages/Home.jsx]", out.Impact.VoiceSurfaces)
	}
}

func TestS03_AC2_loggerServiceHasNoRoutesOrVoice(t *testing.T) {
	dir := newRepo(t, fixture("logger-service"), "change/logger", func(dir string) {
		editFile(t, dir, "logger.go", `Service: "logger-service"`, `Service: "logger-svc"`)
	})
	e := newEnv("change/logger")
	e.project = &common.ProjectConfig{Voice: &common.VoiceConfig{Paths: []string{"voice/**", "src/voice/**"}}}
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if len(out.Impact.UIRoutes) != 0 || len(out.Impact.VoiceSurfaces) != 0 {
		t.Errorf("uiRoutes %v and voiceSurfaces %v must both be empty", out.Impact.UIRoutes, out.Impact.VoiceSurfaces)
	}
	if !contains(out.Impact.Files, "logger.go") || !contains(out.Impact.Symbols, "Normalize") {
		t.Errorf("the changed function must still be found: files %v symbols %v", out.Impact.Files, out.Impact.Symbols)
	}
}

func TestS03_nextStylePagesAreRoutes(t *testing.T) {
	for file, want := range map[string]string{
		"src/pages/index.tsx": "/", "pages/orders/[id].tsx": "/orders/[id]", "app/billing/page.tsx": "/billing",
		"pages/_app.tsx": "", "pages/api/hello.ts": "", "app/layout.tsx": "", "lib/util.ts": "",
	} {
		if got := fileSystemRoute(file); got != want {
			t.Errorf("fileSystemRoute(%q) = %q, want %q", file, got, want)
		}
	}
}
