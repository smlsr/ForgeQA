package skills

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// SSE event names of the self-test stream.
const (
	EventSelftestStarted   = "selftest.started"
	EventSelftestCompleted = "selftest.completed"
)

// startSelftest is POST /v1/skills/{skillKey}/selftest. It stores a running
// row, answers 202 with it, and runs ports.Skills.SelfTest in the background;
// the row then becomes ok, failed or error and the event stream completes.
func (s *Service) startSelftest(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	project, err := s.project(r)
	if err != nil {
		return err
	}
	entry, ok, err := s.cfg.Store.Skill(ctx, chi.URLParam(r, "skillKey"))
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("skill not found")
	}
	row := Selftest{ID: ids.NewPrefixed("st"), ProjectID: project, SkillKey: entry.Key, Version: entry.Version, Status: StatusRunning, CreatedAt: time.Now().UTC()}
	if err := s.cfg.Store.InsertSelftest(ctx, row); err != nil {
		return err
	}
	s.wg.Add(1)
	go s.runSelftest(context.WithoutCancel(ctx), row, entry)
	w.Header().Set("Location", "/v1/skills/"+entry.Key+"/selftest")
	return httpx.WriteJSON(w, http.StatusAccepted, row)
}

func (s *Service) runSelftest(ctx context.Context, row Selftest, entry CatalogEntry) {
	defer s.wg.Done()
	ctx, cancel := context.WithTimeout(ctx, s.cfg.SelftestTimeout)
	defer cancel()

	status, output := s.execSelftest(ctx, entry)
	ctx = context.WithoutCancel(ctx)
	if err := s.cfg.Store.UpdateSelftest(ctx, row.ID, status, output); err != nil {
		logFrom(ctx).Error().Err(err).Str("skill_key", row.SkillKey).Msg("skill_selftest_store_failed")
		return
	}
	row.Status, row.Output = status, output
	s.hub.publish(row.ProjectID, row.SkillKey, row)
}

// execSelftest never returns the error text of a failed run: it can hold paths
// and command output. The cause is logged instead.
func (s *Service) execSelftest(ctx context.Context, entry CatalogEntry) (status string, output []byte) {
	defer func() {
		if p := recover(); p != nil {
			logFrom(ctx).Error().Str("skill_key", entry.Key).Interface("panic", p).Msg("skill_selftest_panic")
			status, output = StatusError, []byte(`{"error":"the self-test crashed"}`)
		}
	}()
	res, err := s.cfg.Skills.SelfTest(ctx, entry.Manifest)
	if err != nil {
		logFrom(ctx).Warn().Err(err).Str("skill_key", entry.Key).Msg("skill_selftest_error")
		return StatusError, []byte(`{"error":"the self-test could not run"}`)
	}
	output, err = json.Marshal(res)
	if err != nil {
		return StatusError, []byte(`{"error":"the self-test result could not be stored"}`)
	}
	if res.Status == common.TestStatusPass {
		return StatusOK, output
	}
	return StatusFailed, output
}

// latestSelftest is GET /v1/skills/{skillKey}/selftest: the newest row of the
// project, the poll target of the 202.
func (s *Service) latestSelftest(w http.ResponseWriter, r *http.Request) error {
	project, err := s.project(r)
	if err != nil {
		return err
	}
	row, ok, err := s.cfg.Store.LatestSelftest(r.Context(), project, chi.URLParam(r, "skillKey"))
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("no self-test has run for this skill")
	}
	return httpx.WriteJSON(w, http.StatusOK, row)
}

// selftestEvents is GET /v1/skills/{skillKey}/selftest/events: a text/event-stream
// that writes selftest.started while the latest run is going and ends after
// selftest.completed. A stream opened after the run finished gets the
// completed event at once.
func (s *Service) selftestEvents(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	project, err := s.project(r)
	if err != nil {
		return err
	}
	key := chi.URLParam(r, "skillKey")
	done, cancel := s.hub.subscribe(project, key)
	defer cancel()
	latest, ok, err := s.cfg.Store.LatestSelftest(ctx, project, key)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("no self-test has run for this skill")
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		return httpx.Internal("streaming is not supported")
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if latest.Status != StatusRunning {
		return writeEvent(w, flusher, EventSelftestCompleted, latest)
	}
	if err := writeEvent(w, flusher, EventSelftestStarted, latest); err != nil {
		return nil
	}
	tick := time.NewTicker(s.cfg.Keepalive)
	defer tick.Stop()
	for {
		select {
		case t := <-done:
			_ = writeEvent(w, flusher, EventSelftestCompleted, t)
			return nil
		case <-tick.C:
			if cur, ok, err := s.cfg.Store.LatestSelftest(ctx, project, key); err == nil && ok && cur.Status != StatusRunning {
				_ = writeEvent(w, flusher, EventSelftestCompleted, cur)
				return nil
			}
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return nil
			}
			flusher.Flush()
		case <-ctx.Done():
			return nil
		case <-s.done:
			return nil
		}
	}
}

func writeEvent(w http.ResponseWriter, f http.Flusher, name string, t Selftest) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return err
	}
	f.Flush()
	return nil
}

// ManifestBody is the GET /v1/skills/{skillKey}/manifest response.
type ManifestBody struct {
	SkillKey  string `json:"skillKey"`
	Version   string `json:"version"`
	SkillYAML string `json:"skillYaml"`
	SkillMD   string `json:"skillMd"`
}

// manifest is GET /v1/skills/{skillKey}/manifest: skill.yaml and SKILL.md as
// text. An imported skill reads them from the object store, a bundled skill
// from the image's skills/ folder; when neither has the file, skill.yaml is
// rendered from the catalog row and SKILL.md is empty.
func (s *Service) manifest(w http.ResponseWriter, r *http.Request) error {
	entry, ok, err := s.cfg.Store.Skill(r.Context(), chi.URLParam(r, "skillKey"))
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("skill not found")
	}
	body := ManifestBody{SkillKey: entry.Key, Version: entry.Version}
	body.SkillYAML, _ = s.readSkillFile(r.Context(), entry, manifestFile)
	body.SkillMD, _ = s.readSkillFile(r.Context(), entry, guideFile)
	if body.SkillYAML == "" {
		if body.SkillYAML, err = renderYAML(entry.Manifest); err != nil {
			return err
		}
	}
	return httpx.WriteJSON(w, http.StatusOK, body)
}

func (s *Service) readSkillFile(ctx context.Context, e CatalogEntry, name string) (string, bool) {
	if s.cfg.Objects != nil && e.SourceDigest != "" {
		rc, _, err := s.cfg.Objects.Get(ctx, objectPrefix(e.Key, e.SourceDigest)+name)
		if err == nil {
			defer func() { _ = rc.Close() }()
			if b, err := io.ReadAll(io.LimitReader(rc, MaxImportBytes)); err == nil {
				return string(b), true
			}
		} else if !errors.Is(err, ports.ErrNotFound) {
			logFrom(ctx).Warn().Err(err).Str("skill_key", e.Key).Msg("skill_manifest_read_failed")
		}
	}
	if s.cfg.Bundled != nil && e.Origin == OriginBundled {
		if b, err := fs.ReadFile(s.cfg.Bundled, e.Key+"/"+name); err == nil {
			return string(b), true
		}
	}
	return "", false
}

func renderYAML(m common.SkillManifest) (string, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	out, err := yaml.Marshal(doc)
	return string(out), err
}
