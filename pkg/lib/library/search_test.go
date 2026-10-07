package library_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
)

const retentionAC = "entries older than 30 days are trimmed"

type seeded struct {
	retention, login, perf common.TestAsset
}

// seed registers three unrelated assets of the project.
func seed(t *testing.T, e *env) seeded {
	t.Helper()
	r := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset
	l := mustRegister(t, e, run("01RUN1"), library.Asset{
		Kind: common.AssetKindTest, SkillKey: "playwright-ui", Path: "tests/web/login_ac1_test.ts", Name: "login redirects to the dashboard",
		Content: []byte("test('login redirects to the dashboard', async ({ page }) => { await page.goto('/login') })"),
		ACIDs:   []string{"AC-1"}, ACTexts: []string{"A user who signs in lands on the dashboard."},
	}).Asset
	p := mustRegister(t, e, run("01RUN1"), library.Asset{
		Kind: common.AssetKindK6, SkillKey: "k6-perf", Path: "tests/perf/checkout.k6.js", Name: "checkout p95 under 400 ms",
		Content: []byte("export const options = { thresholds: { http_req_duration: ['p(95)<400'] } }"),
		ACIDs:   []string{"AC-3"}, ACTexts: []string{"Checkout responds within 400 ms at the 95th percentile."},
	}).Asset
	return seeded{retention: r, login: l, perf: p}
}

func TestLibrary_AC4_searchRanksTheRetentionAssetFirst(t *testing.T) {
	e := newEnv(t)
	s := seed(t, e)

	got, err := e.lib.Search(ctx, project, library.Query{ACText: retentionAC})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("Search returned %d assets, want 3", len(got))
	}
	top := got[0]
	if top.Asset.ID != s.retention.ID {
		t.Fatalf("first = %s, want the retention asset; ranking %v", top.Asset.Name, names(got))
	}
	if top.Score <= got[1].Score || top.Score <= 0 || top.Score > 1 {
		t.Errorf("scores = %v, want the retention score highest and in (0,1]", scores(got))
	}
	if top.Method != library.MethodEmbedding {
		t.Errorf("method = %s, want embedding", top.Method)
	}
	if !reflect.DeepEqual(top.MatchedOn, []string{"provenance.acText", "content"}) {
		t.Errorf("matchedOn = %v, want [provenance.acText content]", top.MatchedOn)
	}
	if !top.Candidate {
		t.Errorf("a fresh asset is not flagged candidate")
	}
	if e.embed.calls[0][0] != library.EmbedModel {
		t.Errorf("embedded with %q, want %q", e.embed.calls[0][0], library.EmbedModel)
	}
	if e.embed.calls[0][1] != retentionAC {
		t.Errorf("first embedded text = %q, want the query", e.embed.calls[0][1])
	}
	doc := strings.Join(e.embed.calls[0][2:], "\n")
	if !strings.Contains(doc, "TestRetention_AC1_trimsOldEntries") || !strings.Contains(doc, "Entries older than 30 days are trimmed from the stream.") || !strings.Contains(doc, "stream.Trim") {
		t.Errorf("search documents %q lack the name, the criterion or the content", doc)
	}
}

func TestLibrary_AC4_searchCachesDocumentVectors(t *testing.T) {
	e := newEnv(t)
	seed(t, e)
	for range 2 {
		if _, err := e.lib.Search(ctx, project, library.Query{ACText: retentionAC}); err != nil {
			t.Fatalf("Search: %v", err)
		}
	}
	if len(e.embed.calls[0]) != 5 || len(e.embed.calls[1]) != 2 {
		t.Errorf("embed calls carried %d and %d texts, want the model + query + 3 docs, then the model + query only", len(e.embed.calls[0]), len(e.embed.calls[1]))
	}
}

func TestLibrary_AC4_forReuseReturnsApprovedBeforeCandidates(t *testing.T) {
	e := newEnv(t)
	best := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset
	older := retentionAsset()
	older.Path, older.Name = "tests/redis/purge_ac2_test.go", "TestPurge_AC2_dropsExpiredKeys"
	older.Content = []byte("func TestPurge(t *testing.T) { redis.DropExpired() }")
	older.ACTexts = []string{"Expired keys are dropped."}
	weak := mustRegister(t, e, run("01RUN1"), older).Asset
	other := retentionAsset()
	other.SkillKey, other.Path, other.Name = "gotest-unit", "pkg/trim/trim_test.go", "TestTrim"
	other.Content = []byte("func TestTrim(t *testing.T) {}")
	elsewhere := mustRegister(t, e, run("01RUN1"), other).Asset
	retired := retentionAsset()
	retired.Path, retired.Name, retired.Content = "tests/redis/old_ac9_test.go", "TestOld_AC9_trimsEntries", []byte("// entries older than 30 days are trimmed (old)")
	gone := mustRegister(t, e, run("01RUN1"), retired).Asset
	if _, err := e.lib.Retire(ctx, gone.ID, "user-ana", "obsolete"); err != nil {
		t.Fatalf("Retire: %v", err)
	}
	if _, err := e.lib.Approve(ctx, weak.ID, "user-ana", "reviewed"); err != nil {
		t.Fatalf("Approve: %v", err)
	}

	got, err := e.lib.ForReuse(ctx, project, nil, "redis-inject", retentionAC)
	if err != nil {
		t.Fatalf("ForReuse: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("ForReuse = %v, want the approved and the candidate redis-inject assets only", names(got))
	}
	if got[0].Asset.ID != weak.ID || got[0].Candidate {
		t.Errorf("first = %s candidate=%v, want the approved asset first", got[0].Asset.Name, got[0].Candidate)
	}
	if got[1].Asset.ID != best.ID || !got[1].Candidate {
		t.Errorf("second = %s candidate=%v, want the better-matching candidate flagged second", got[1].Asset.Name, got[1].Candidate)
	}
	if got[1].Score <= got[0].Score {
		t.Errorf("setup: the candidate must out-score the approved asset (%v), otherwise the ordering proves nothing", scores(got))
	}
	for _, m := range got {
		if m.Asset.ID == elsewhere.ID || m.Asset.ID == gone.ID {
			t.Errorf("ForReuse returned %s, which is another skill or retired", m.Asset.Name)
		}
	}
}

func TestLibrary_AC4_forReuseSkipsAssetsMarkedNotReusable(t *testing.T) {
	e := newEnv(t)
	a := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset
	rec := stored(t, e, a.ID)
	rec.Asset.Reusable = false
	if err := e.store.Save(ctx, rec, nil); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := e.lib.ForReuse(ctx, project, nil, "", retentionAC)
	if err != nil || len(got) != 0 {
		t.Errorf("ForReuse = %v, %v; want none", names(got), err)
	}
}

func TestLibrary_AC5_searchFallsBackToTrigramsWhenTheEmbedderFails(t *testing.T) {
	for name, opt := range map[string]envOpt{
		"embedder returns an error": func(_ *library.Deps, e *env) { e.embed.fail = errors.New("qa-embed down") },
		"no embedder configured":    withoutEmbedder(),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, opt)
			s := seed(t, e)
			got, err := e.lib.Search(ctx, project, library.Query{ACText: retentionAC})
			if err != nil {
				t.Fatalf("Search: %v", err)
			}
			if got[0].Asset.ID != s.retention.ID || got[0].Method != library.MethodTrigram {
				t.Fatalf("first = %s via %s, want the retention asset via trigram; ranking %v", got[0].Asset.Name, got[0].Method, names(got))
			}
			if got[0].Score <= got[1].Score || got[0].Score > 1 {
				t.Errorf("scores = %v", scores(got))
			}
			if len(got[0].MatchedOn) == 0 {
				t.Errorf("matchedOn is empty")
			}
		})
	}
}

func TestLibrary_AC5_searchFallsBackWhenVectorsDisagreeInSize(t *testing.T) {
	e := newEnv(t, func(d *library.Deps, _ *env) { d.Models = shortVectors{} })
	s := seed(t, e)
	got, err := e.lib.Search(ctx, project, library.Query{ACText: retentionAC})
	if err != nil || got[0].Asset.ID != s.retention.ID || got[0].Method != library.MethodTrigram {
		t.Fatalf("Search = %v via %v, %v; want trigram fallback with retention first", names(got), got[0].Method, err)
	}
}

func TestLibrary_AC5_searchFilters(t *testing.T) {
	e := newEnv(t)
	s := seed(t, e)
	if _, err := e.lib.Approve(ctx, s.login.ID, "user-ana", ""); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if _, err := e.lib.Retire(ctx, s.perf.ID, "user-ana", "slow"); err != nil {
		t.Fatalf("Retire: %v", err)
	}
	cases := []struct {
		name string
		q    library.Query
		want []string
	}{
		{"default hides retired", library.Query{}, []string{s.login.Name, s.retention.Name}},
		{"status retired", library.Query{Status: common.AssetApprovalRetired}, []string{s.perf.Name}},
		{"status approved", library.Query{Status: common.AssetApprovalApproved}, []string{s.login.Name}},
		{"status candidate", library.Query{Status: common.AssetApprovalCandidate}, []string{s.retention.Name}},
		{"skill", library.Query{SkillKey: "playwright-ui"}, []string{s.login.Name}},
		{"kinds", library.Query{Kinds: []common.AssetKind{common.AssetKindK6, common.AssetKindTest}, Status: common.AssetApprovalRetired}, []string{s.perf.Name}},
		{"area as path prefix", library.Query{Areas: []string{"tests/redis"}}, []string{s.retention.Name}},
		{"area as path segment", library.Query{Areas: []string{"web"}}, []string{s.login.Name}},
		{"no area match", library.Query{Areas: []string{"voice"}}, nil},
		{"limit", library.Query{Limit: 1}, []string{s.login.Name}},
	}
	for _, c := range cases {
		got, err := e.lib.Search(ctx, project, c.q)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !reflect.DeepEqual(names(got), c.want) {
			t.Errorf("%s: got %v, want %v", c.name, names(got), c.want)
		}
	}
}

func TestLibrary_AC5_searchIsScopedToTheProject(t *testing.T) {
	e := newEnv(t)
	seed(t, e)
	got, err := e.lib.Search(ctx, "01OTHERPROJECT", library.Query{ACText: retentionAC})
	if err != nil || len(got) != 0 {
		t.Errorf("Search in another project = %v, %v; want none", names(got), err)
	}
	if n := e.embed.embedCalls(); n != 0 {
		t.Errorf("an empty project still called the embedder %d times", n)
	}
}

func TestLibrary_AC5_searchWithoutTextListsApprovedFirst(t *testing.T) {
	e := newEnv(t)
	s := seed(t, e)
	if _, err := e.lib.Approve(ctx, s.perf.ID, "user-ana", ""); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	got, err := e.lib.Search(ctx, project, library.Query{})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	want := []string{s.perf.Name, s.retention.Name, s.login.Name}
	if !reflect.DeepEqual(names(got), want) {
		t.Errorf("order = %v, want approved first then by path: %v", names(got), want)
	}
	if got[0].Method != library.MethodNone || got[0].Score != 0 {
		t.Errorf("unranked result = %+v", got[0])
	}
	if e.embed.embedCalls() != 0 {
		t.Errorf("an empty query called the embedder")
	}
}

func TestLibrary_AC5_searchEqualScoresOrderByID(t *testing.T) {
	e := newEnv(t)
	a := retentionAsset()
	var ids []string
	for _, n := range []string{"a", "b", "c"} {
		x := a
		x.Path, x.Name = "tests/redis/"+n+"_test.go", "Same"
		x.Content, x.ACTexts = []byte("same body"), []string{"same text"}
		ids = append(ids, mustRegister(t, e, run("r"), x).Asset.ID)
	}
	got, err := e.lib.Search(ctx, project, library.Query{ACText: "same text"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Asset.ID > got[i].Asset.ID {
			t.Errorf("equal scores are not ordered by id: %v", ids)
		}
	}
}

func TestLibrary_AC5_matchedOnSaysSemanticWhenOnlyTheEmbeddingLinks(t *testing.T) {
	e := newEnv(t, func(d *library.Deps, _ *env) { d.Models = constVectors{} })
	a := retentionAsset()
	a.ACTexts = []string{"zzz"}
	mustRegister(t, e, run("r"), a)
	got, err := e.lib.Search(ctx, project, library.Query{ACText: "qqq"})
	if err != nil || len(got) != 1 {
		t.Fatalf("Search = %v, %v", got, err)
	}
	if got[0].Score != 1 || !reflect.DeepEqual(got[0].MatchedOn, []string{"semantic"}) {
		t.Errorf("score %v matchedOn %v, want 1 and [semantic]", got[0].Score, got[0].MatchedOn)
	}
}

// shortVectors returns vectors of different sizes, which cannot be compared.
type shortVectors struct{}

func (shortVectors) Complete(context.Context, common.ModelRequest) (common.ModelResponse, error) {
	return common.ModelResponse{}, errors.New("not used")
}

func (shortVectors) Embed(_ context.Context, _ string, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = make([]float32, 2+i)
		out[i][0] = 1
	}
	return out, nil
}

// constVectors embeds every text to the same vector.
type constVectors struct{ shortVectors }

func (constVectors) Embed(_ context.Context, _ string, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{1, 0}
	}
	return out, nil
}

func names(m []library.Match) []string {
	var out []string
	for _, x := range m {
		out = append(out, x.Asset.Name)
	}
	return out
}

func scores(m []library.Match) []float64 {
	var out []float64
	for _, x := range m {
		out = append(out, x.Score)
	}
	return out
}

func TestLibrary_AC5_fingerprintNormalization(t *testing.T) {
	base := "package x\n\nfunc TestA(t *testing.T) {\n\tcheck()\n}\n"
	same := map[string]string{
		"CRLF":                     "package x\r\n\r\nfunc TestA(t *testing.T) {\r\n\tcheck()\r\n}\r\n",
		"CR only":                  "package x\r\rfunc TestA(t *testing.T) {\r\tcheck()\r}\r",
		"trailing spaces":          "package x  \n\nfunc TestA(t *testing.T) {\t\n\tcheck()   \n}\n",
		"no final newline":         "package x\n\nfunc TestA(t *testing.T) {\n\tcheck()\n}",
		"extra blank lines at end": "package x\n\nfunc TestA(t *testing.T) {\n\tcheck()\n}\n\n\n",
		"leading blank lines":      "\n\npackage x\n\nfunc TestA(t *testing.T) {\n\tcheck()\n}\n",
		"byte order mark":          "\xEF\xBB\xBF" + base,
	}
	want := library.Fingerprint([]byte(base))
	if len(want) != 64 {
		t.Fatalf("fingerprint %q is not a sha256 in hex", want)
	}
	for name, body := range same {
		if got := library.Fingerprint([]byte(body)); got != want {
			t.Errorf("%s: fingerprint differs from the normalized one", name)
		}
	}
	different := map[string]string{
		"changed code":        "package x\n\nfunc TestA(t *testing.T) {\n\tcheck2()\n}\n",
		"changed indentation": "package x\n\nfunc TestA(t *testing.T) {\n    check()\n}\n",
		"changed blank line":  "package x\nfunc TestA(t *testing.T) {\n\tcheck()\n}\n",
	}
	for name, body := range different {
		if library.Fingerprint([]byte(body)) == want {
			t.Errorf("%s: fingerprint did not change", name)
		}
	}
}

func TestLibrary_AC5_binaryContentIsHashedRaw(t *testing.T) {
	wav := []byte("RIFF\r\n\x00\x00WAVE  \r\n")
	if got := library.Fingerprint(wav); got != library.FingerprintRaw(wav) {
		t.Errorf("content with a NUL byte was normalized")
	}
	invalid := []byte{0xff, 0xfe, '\r', '\n', ' '}
	if got := library.Fingerprint(invalid); got != library.FingerprintRaw(invalid) {
		t.Errorf("invalid UTF-8 was normalized")
	}
	text := []byte("a \r\n")
	if library.Fingerprint(text) == library.FingerprintRaw(text) {
		t.Errorf("text was not normalized")
	}
	if library.Fingerprint(nil) != library.FingerprintRaw(nil) {
		t.Errorf("empty content differs")
	}
}

func TestLibrary_AC5_wavKindIsRawEvenWhenItLooksLikeText(t *testing.T) {
	e := newEnv(t)
	body := []byte("fake wav \r\n")
	a := library.Asset{Kind: common.AssetKindWav, SkillKey: "twoway-voice", Path: "v/a.wav", Name: "a.wav", Content: body}
	reg := mustRegister(t, e, run("r"), a)
	if reg.Asset.Fingerprint != library.FingerprintRaw(body) {
		t.Errorf("wav kind was normalized")
	}
	crlf := a
	crlf.Content = []byte("fake wav \n")
	if v2 := mustRegister(t, e, run("r"), crlf); v2.Version != 2 {
		t.Errorf("a byte change in a wav did not make a new version")
	}
}

func TestLibrary_AC5_registerIgnoresLineEndingNoise(t *testing.T) {
	e := newEnv(t)
	a := mustRegister(t, e, run("r1"), retentionAsset())
	crlf := retentionAsset()
	crlf.Content = []byte(strings.ReplaceAll(retentionTest, "\n", "\r\n"))
	b := mustRegister(t, e, run("r2"), crlf)
	if b.Changed || b.Version != 1 || b.Asset.ID != a.Asset.ID {
		t.Errorf("CRLF checkout registered as %+v, want no new version", b)
	}
}
