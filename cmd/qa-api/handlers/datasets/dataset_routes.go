package datasets

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

// datasetView is the wire form of one stored dataset version. Schema is set on
// the detail response only.
type datasetView struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     int            `json:"version"`
	Seed        int64          `json:"seed"`
	RowCounts   map[string]int `json:"rowCounts"`
	Fingerprint string         `json:"fingerprint"`
	ObjectKey   string         `json:"objectKey"`
	CreatedAt   string         `json:"createdAt"`
	Schema      map[string]any `json:"schema,omitempty"`
}

func viewOf(rec datasets.Record, withSchema bool) (datasetView, error) {
	v := datasetView{
		ID: rec.ID, Name: rec.Name, Version: rec.Version, Seed: rec.Seed, RowCounts: rec.RowCounts,
		Fingerprint: rec.Fingerprint, ObjectKey: rec.ObjectKey, CreatedAt: rec.CreatedAt.UTC().Format(time.RFC3339),
	}
	if v.RowCounts == nil {
		v.RowCounts = map[string]int{}
	}
	if withSchema {
		schema, err := rec.Schema.Map()
		if err != nil {
			return v, err
		}
		v.Schema = schema
	}
	return v, nil
}

type createDatasetRequest struct {
	Name   string         `json:"name"`
	Schema map[string]any `json:"schema"`
	Seed   *int64         `json:"seed"`
	Rows   map[string]int `json:"rows"`
}

type regenerateRequest struct {
	Seed *int64 `json:"seed"`
}

// listDatasets answers GET /v1/datasets: every stored version of the project,
// ordered by name and version.
func (a *api) listDatasets(w http.ResponseWriter, r *http.Request) error {
	_, project, err := a.caller(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	recs, next, err := a.Catalog.ListPage(r.Context(), project, limit, cursor)
	if err != nil {
		return mapError(err)
	}
	items := make([]datasetView, 0, len(recs))
	for _, rec := range recs {
		v, err := viewOf(rec, false)
		if err != nil {
			return err
		}
		items = append(items, v)
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

// createDataset answers POST /v1/datasets. The same name, schema and seed give
// the version stored before, with the same fingerprint, so a repeated call is
// safe. A schema the engine refuses is a 422 that names the fields; a table
// above datasets.maxRows is a 422 too_many_rows.
func (a *api) createDataset(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := a.caller(r)
	if err != nil {
		return err
	}
	var req createDatasetRequest
	if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	if len(req.Schema) == 0 {
		return unprocessable(CodeInvalidSchema, "schema is required")
	}
	schema, err := datasets.SchemaFromMap(req.Schema)
	if err != nil {
		return mapError(err)
	}
	if req.Name != "" {
		schema.Name = req.Name
	}
	if err := a.fillRows(r.Context(), project, &schema, req.Rows); err != nil {
		return err
	}
	if err := datasets.Validate(schema); err != nil {
		return mapError(err)
	}
	eng, err := a.engine(r.Context(), claims, project)
	if err != nil {
		return err
	}
	var seed int64
	if req.Seed != nil {
		seed = *req.Seed
	}
	ds, err := eng.Generate(r.Context(), schema, seed, datasets.FormatJSON)
	if err != nil {
		return mapError(err)
	}
	v, err := viewOf(ds.Record, true)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusCreated, v)
}

// fillRows applies the rows override and the project default to every table and
// refuses a table above datasets.maxRows.
func (a *api) fillRows(ctx context.Context, project string, s *datasets.Schema, override map[string]int) error {
	known := map[string]bool{}
	for _, t := range s.Tables {
		known[t.Name] = true
	}
	for name, n := range override {
		if !known[name] {
			return unprocessable(CodeInvalidSchema, fmt.Sprintf("rows: table %q is not in the schema", name))
		}
		if n < 1 {
			return unprocessable(CodeInvalidSchema, fmt.Sprintf("rows.%s: %d must be at least 1", name, n))
		}
	}
	def := a.defaultRows(ctx, project)
	for i := range s.Tables {
		t := &s.Tables[i]
		if n, ok := override[t.Name]; ok {
			t.Rows = n
		}
		if t.Rows == 0 {
			t.Rows = def
		}
		if t.Rows > a.MaxRows {
			return unprocessable(CodeTooManyRows, fmt.Sprintf("table %s asks for %d rows; datasets.maxRows is %d", t.Name, t.Rows, a.MaxRows))
		}
	}
	return nil
}

// defaultRows is datasets.defaultRows of the project, or the engine default
// when the project sets none or its configuration cannot be read.
func (a *api) defaultRows(ctx context.Context, project string) int {
	if a.Config == nil {
		return datasets.DefaultRows
	}
	cfg, _, err := a.Config.Effective(ctx, project)
	if err != nil || cfg.Datasets == nil || cfg.Datasets.DefaultRows <= 0 {
		return datasets.DefaultRows
	}
	return cfg.Datasets.DefaultRows
}

// getDataset answers GET /v1/datasets/{id}. A dataset of another project is a 404.
func (a *api) getDataset(w http.ResponseWriter, r *http.Request) error {
	_, project, err := a.caller(r)
	if err != nil {
		return err
	}
	rec, err := a.Catalog.Get(r.Context(), project, chi.URLParam(r, "id"))
	if err != nil {
		return mapError(err)
	}
	v, err := viewOf(rec, true)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, v)
}

// downloadDataset answers GET /v1/datasets/{id}/download with a 302 to a signed
// link of the canonical data file of that version.
func (a *api) downloadDataset(w http.ResponseWriter, r *http.Request) error {
	_, project, err := a.caller(r)
	if err != nil {
		return err
	}
	rec, err := a.Catalog.Get(r.Context(), project, chi.URLParam(r, "id"))
	if err != nil {
		return mapError(err)
	}
	if _, err := a.Store.Head(r.Context(), rec.ObjectKey); err != nil {
		return mapError(err)
	}
	url, err := a.Store.SignedURL(r.Context(), rec.ObjectKey, a.DownloadTTL)
	if err != nil {
		return mapError(err)
	}
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}

// regenerateDataset answers POST /v1/datasets/{id}/regenerate: the schema of the
// latest version of that dataset name with a new seed, as the next version.
// Earlier versions stay downloadable. Without a seed in the body the next seed
// after the latest version's is used. A seed that was generated before gives
// that version again, with 200 instead of 201.
func (a *api) regenerateDataset(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := a.caller(r)
	if err != nil {
		return err
	}
	var req regenerateRequest
	if err := readOptionalJSON(r, &req); err != nil {
		return err
	}
	rec, err := a.Catalog.Get(r.Context(), project, chi.URLParam(r, "id"))
	if err != nil {
		return mapError(err)
	}
	eng, err := a.engine(r.Context(), claims, project)
	if err != nil {
		return err
	}
	versions, err := eng.Versions(r.Context(), rec.Name)
	if err != nil {
		return mapError(err)
	}
	latest := versions[len(versions)-1]
	seed := latest.Seed + 1
	if req.Seed != nil {
		seed = *req.Seed
	}
	ds, err := eng.Regenerate(r.Context(), rec.Name, seed)
	if err != nil {
		return mapError(err)
	}
	status := http.StatusOK
	if ds.Record.Version > latest.Version {
		status = http.StatusCreated
	}
	v, err := viewOf(ds.Record, true)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, status, v)
}
