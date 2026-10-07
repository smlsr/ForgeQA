package datasets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	libds "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Error codes this package adds to the httpx vocabulary.
const (
	// CodeTooManyRows answers a table that asks for more rows than datasets.maxRows.
	CodeTooManyRows = "too_many_rows"
	// CodeInvalidSchema answers a schema the dataset engine refuses.
	CodeInvalidSchema = "invalid_schema"
)

// datasetView is one dataset version on the wire.
type datasetView struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     int            `json:"version"`
	Seed        int64          `json:"seed"`
	RowCounts   map[string]int `json:"rowCounts"`
	Fingerprint string         `json:"fingerprint"`
	ObjectKey   string         `json:"objectKey"`
	CreatedAt   time.Time      `json:"createdAt"`
	Schema      map[string]any `json:"schema,omitempty"`
}

func viewOf(rec libds.Record, withSchema bool) (datasetView, error) {
	v := datasetView{
		ID: rec.ID, Name: rec.Name, Version: rec.Version, Seed: rec.Seed, RowCounts: rec.RowCounts,
		Fingerprint: rec.Fingerprint, ObjectKey: rec.ObjectKey, CreatedAt: rec.CreatedAt,
	}
	if v.RowCounts == nil {
		v.RowCounts = map[string]int{}
	}
	if withSchema {
		m, err := rec.Schema.Map()
		if err != nil {
			return datasetView{}, err
		}
		v.Schema = m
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

// scope is the verified caller and project of a request.
type scope struct {
	tenantID  string
	projectID string
}

func requestScope(r *http.Request) (scope, error) {
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok {
		return scope{}, httpx.Unauthorized("authentication required")
	}
	project := auth.ProjectFrom(r.Context())
	if project == "" {
		return scope{}, httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return scope{tenantID: claims.TenantID, projectID: project}, nil
}

// engine returns the dataset engine of the caller's project. Engines are kept
// per (tenant, project) so concurrent requests share the engine's write lock.
func (h *handlers) engine(s scope) (*libds.Engine, error) {
	key := s.tenantID + "\x00" + s.projectID
	h.mu.Lock()
	defer h.mu.Unlock()
	if e, ok := h.engines[key]; ok {
		return e, nil
	}
	e, err := libds.New(libds.Config{
		ProjectID:   s.projectID,
		Store:       h.cfg.ObjectStore,
		Catalog:     h.cfg.Catalog,
		KeyPrefix:   "qa/" + s.tenantID + "/" + s.projectID + "/",
		DefaultRows: h.cfg.DefaultRows,
	})
	if err != nil {
		return nil, err
	}
	h.engines[key] = e
	return e, nil
}

func (h *handlers) maxRows(ctx context.Context, projectID string) int {
	if h.cfg.MaxRows != nil {
		if n := h.cfg.MaxRows(ctx, projectID); n > 0 {
			return n
		}
	}
	return DefaultMaxRows
}

// createDataset is POST /v1/datasets.
func (h *handlers) createDataset(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		s, err := requestScope(r)
		if err != nil {
			return err
		}
		var body createDatasetRequest
		if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
			return err
		}
		if body.Schema == nil {
			return httpx.Unprocessable("schema is required")
		}
		schema, err := libds.SchemaFromMap(body.Schema)
		if err != nil {
			return schemaError(w, err)
		}
		if body.Name != "" {
			schema.Name = body.Name
		}
		if err := applyRows(&schema, body.Rows); err != nil {
			return schemaError(w, err)
		}
		if bad := h.tooManyRows(r.Context(), s.projectID, schema); bad != "" {
			return writeRowsError(w, bad, h.maxRows(r.Context(), s.projectID))
		}
		seed := int64(0)
		if body.Seed != nil {
			seed = *body.Seed
		}
		e, err := h.engine(s)
		if err != nil {
			return err
		}
		ds, err := e.Generate(r.Context(), schema, seed, libds.FormatJSON)
		if err != nil {
			return datasetError(w, err)
		}
		return writeDataset(w, http.StatusCreated, ds.Record)
	})(w, r)
}

// applyRows sets the row count of each table named in rows. A name that is not
// a table of the schema is a validation error.
func applyRows(schema *libds.Schema, rows map[string]int) error {
	if len(rows) == 0 {
		return nil
	}
	known := map[string]int{}
	for i, t := range schema.Tables {
		known[t.Name] = i
	}
	names := make([]string, 0, len(rows))
	for n := range rows {
		names = append(names, n)
	}
	sort.Strings(names)
	var issues []libds.Issue
	for _, n := range names {
		i, ok := known[n]
		if !ok {
			issues = append(issues, libds.Issue{Code: libds.CodeTableInvalid, Path: n, Message: "rows names a table that is not in the schema"})
			continue
		}
		schema.Tables[i].Rows = rows[n]
	}
	if len(issues) > 0 {
		return &libds.ValidationError{Issues: issues}
	}
	return nil
}

// tooManyRows returns "table: rows" of the first table above datasets.maxRows,
// or "" when every table fits.
func (h *handlers) tooManyRows(ctx context.Context, projectID string, schema libds.Schema) string {
	limit := h.maxRows(ctx, projectID)
	for _, t := range schema.Tables {
		if t.Rows > limit {
			return t.Name + ": " + strconv.Itoa(t.Rows)
		}
	}
	return ""
}

func writeRowsError(w http.ResponseWriter, bad string, limit int) error {
	table, rows, _ := strings.Cut(bad, ": ")
	httpx.WriteError(w, http.StatusUnprocessableEntity, CodeTooManyRows,
		fmt.Sprintf("table %s asks for %s rows; datasets.maxRows is %d", table, rows, limit))
	return nil
}

// listDatasets is GET /v1/datasets.
func (h *handlers) listDatasets(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		s, err := requestScope(r)
		if err != nil {
			return err
		}
		limit, cursor, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		rows, err := h.cfg.Catalog.ListAll(r.Context(), s.projectID)
		if err != nil {
			return err
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Name != rows[j].Name {
				return rows[i].Name < rows[j].Name
			}
			return rows[i].Version < rows[j].Version
		})
		start := 0
		if cursor != "" {
			name, version, ok := parseDatasetCursor(cursor)
			if !ok {
				return httpx.BadRequest("cursor is not valid")
			}
			start = sort.Search(len(rows), func(i int) bool {
				return rows[i].Name > name || (rows[i].Name == name && rows[i].Version > version)
			})
		}
		end := min(start+limit, len(rows))
		items := make([]datasetView, 0, end-start)
		for _, rec := range rows[start:end] {
			v, err := viewOf(rec, false)
			if err != nil {
				return err
			}
			items = append(items, v)
		}
		next := ""
		if end < len(rows) {
			last := rows[end-1]
			next = last.Name + ":" + strconv.Itoa(last.Version)
		}
		return reply(w, http.StatusOK, httpx.PageResponse(items, next))
	})(w, r)
}

func parseDatasetCursor(c string) (name string, version int, ok bool) {
	i := strings.LastIndex(c, ":")
	if i <= 0 {
		return "", 0, false
	}
	v, err := strconv.Atoi(c[i+1:])
	if err != nil {
		return "", 0, false
	}
	return c[:i], v, true
}

// getDataset is GET /v1/datasets/{id}.
func (h *handlers) getDataset(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		rec, _, err := h.record(r)
		if err != nil {
			return err
		}
		return writeDataset(w, http.StatusOK, rec)
	})(w, r)
}

// record loads the dataset named by {id} in the caller's project. A dataset of
// another project is a 404.
func (h *handlers) record(r *http.Request) (libds.Record, *libds.Engine, error) {
	s, err := requestScope(r)
	if err != nil {
		return libds.Record{}, nil, err
	}
	e, err := h.engine(s)
	if err != nil {
		return libds.Record{}, nil, err
	}
	rec, err := e.Record(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, ports.ErrNotFound) {
		return libds.Record{}, nil, httpx.NotFound("dataset not found")
	}
	return rec, e, err
}

// downloadDataset is GET /v1/datasets/{id}/download. It answers 302 with a
// signed URL of data.json, or of the stored file named by ?file= (for example
// data.sql or orders.csv).
func (h *handlers) downloadDataset(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		rec, _, err := h.record(r)
		if err != nil {
			return err
		}
		key := rec.ObjectKey
		if file := r.URL.Query().Get("file"); file != "" {
			if strings.ContainsAny(file, "/\\") || file == "." || file == ".." {
				return httpx.BadRequest("file must be a plain file name")
			}
			key = key[:strings.LastIndex(key, "/")+1] + file
		}
		if _, err := h.cfg.ObjectStore.Head(r.Context(), key); err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return httpx.NotFound("dataset file not found")
			}
			return err
		}
		url, err := h.cfg.ObjectStore.SignedURL(r.Context(), key, h.cfg.DownloadTTL)
		if err != nil {
			return err
		}
		http.Redirect(w, r, url, http.StatusFound)
		return nil
	})(w, r)
}

// regenerateDataset is POST /v1/datasets/{id}/regenerate. The body is optional:
// {"seed": N}. Without a seed the next one after the latest version's is used,
// so the call always yields a new version.
func (h *handlers) regenerateDataset(w http.ResponseWriter, r *http.Request) {
	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		rec, e, err := h.record(r)
		if err != nil {
			return err
		}
		var body regenerateRequest
		raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
		if err != nil {
			return httpx.BadRequest("request body could not be read")
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			r.Body = io.NopCloser(bytes.NewReader(raw))
			if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
				return err
			}
		}
		seed := rec.Seed + 1
		if body.Seed != nil {
			seed = *body.Seed
		} else {
			versions, err := e.Versions(r.Context(), rec.Name)
			if err != nil {
				return err
			}
			for _, v := range versions {
				seed = max(seed, v.Seed+1)
			}
		}
		ds, err := e.Generate(r.Context(), rec.Schema, seed, libds.FormatJSON)
		if err != nil {
			return datasetError(w, err)
		}
		return writeDataset(w, http.StatusCreated, ds.Record)
	})(w, r)
}

func writeDataset(w http.ResponseWriter, status int, rec libds.Record) error {
	v, err := viewOf(rec, true)
	if err != nil {
		return err
	}
	return reply(w, status, v)
}

type issuesBody struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Issues  []libds.Issue `json:"issues,omitempty"`
}

// schemaError answers a schema the engine refuses with 422 invalid_schema; the
// message and the issues name each offending table or column.
func schemaError(w http.ResponseWriter, err error) error {
	var ve *libds.ValidationError
	body := issuesBody{Code: CodeInvalidSchema, Message: err.Error()}
	if errors.As(err, &ve) {
		body.Issues = ve.Issues
	}
	return reply(w, http.StatusUnprocessableEntity, body)
}

// datasetError maps an engine error to its response.
func datasetError(w http.ResponseWriter, err error) error {
	var ve *libds.ValidationError
	switch {
	case errors.As(err, &ve):
		return schemaError(w, err)
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(err.Error())
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound("dataset not found")
	case errors.Is(err, ports.ErrConflict):
		return httpx.Conflict("another request is writing the same dataset; retry")
	}
	return err
}

// reply writes v as JSON. A failure to encode is already answered with a 500 by
// WriteJSON, and one to write means the client is gone, so neither is returned.
func reply(w http.ResponseWriter, status int, v any) error {
	_ = httpx.WriteJSON(w, status, v)
	return nil
}
