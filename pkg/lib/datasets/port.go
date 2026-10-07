package datasets

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Port adapts an Engine to ports.Datasets, which S06 and S09 and the authoring
// worker consume.
type Port struct{ engine *Engine }

var _ ports.Datasets = (*Port)(nil)

// NewPort returns the ports.Datasets view of e.
func NewPort(e *Engine) *Port { return &Port{engine: e} }

// Generate implements ports.Datasets. The schema is a Schema document. The older
// port shape {"tables": {"users": {"rows": 3, "columns": {"id": "int"}}}} is
// accepted too and read as int, string, bool and float generators. An empty or
// invalid schema returns ErrInvalid.
func (p *Port) Generate(ctx context.Context, schema map[string]any, seed int64) (common.GeneratedDataset, error) {
	s, err := portSchema(schema)
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	ds, err := p.engine.Generate(ctx, s, seed, FormatJSON)
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	return toGenerated(ds.Record, ds.Files[0].Content)
}

// Load implements ports.Datasets.
func (p *Port) Load(ctx context.Context, id string) (common.GeneratedDataset, error) {
	rec, err := p.engine.Record(ctx, id)
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	rc, err := p.engine.Load(ctx, id)
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	defer rc.Close()
	raw, err := io.ReadAll(rc)
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	return toGenerated(rec, raw)
}

func toGenerated(rec Record, canonical []byte) (common.GeneratedDataset, error) {
	var doc struct {
		Tables map[string][]map[string]any `json:"tables"`
	}
	if err := json.Unmarshal(canonical, &doc); err != nil {
		return common.GeneratedDataset{}, fmt.Errorf("datasets: stored data of %s is not JSON: %w", rec.ID, err)
	}
	schema, err := rec.Schema.Map()
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	created := common.NewTimestamp(rec.CreatedAt)
	return common.GeneratedDataset{
		Dataset: common.Dataset{
			ID: rec.ID, ProjectID: rec.ProjectID, Name: rec.Name, Version: rec.Version, Schema: schema, Seed: rec.Seed,
			RowCounts: rec.RowCounts, ObjectKey: rec.ObjectKey, Fingerprint: rec.Fingerprint, CreatedAt: &created,
		},
		Rows: doc.Tables,
	}, nil
}

func portSchema(m map[string]any) (Schema, error) {
	if tables, ok := m["tables"].(map[string]any); ok {
		return legacySchema(m, tables)
	}
	return SchemaFromMap(m)
}

var legacyGenerators = map[string]string{"int": "int", "string": "text", "bool": "bool", "float": "float"}

func legacySchema(m, tables map[string]any) (Schema, error) {
	name, _ := m["name"].(string)
	if name == "" {
		name = "dataset"
	}
	s := Schema{Name: name}
	names := make([]string, 0, len(tables))
	for n := range tables {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, tn := range names {
		spec, _ := tables[tn].(map[string]any)
		t := Table{Name: tn}
		switch n := spec["rows"].(type) {
		case int:
			t.Rows = n
		case int64:
			t.Rows = int(n)
		case float64:
			t.Rows = int(n)
		}
		if t.Rows <= 0 {
			return Schema{}, &ValidationError{Issues: []Issue{{Code: CodeRowsOutOfRange, Path: tn, Message: "table needs a positive rows"}}}
		}
		cols, _ := spec["columns"].(map[string]any)
		cn := make([]string, 0, len(cols))
		for c := range cols {
			cn = append(cn, c)
		}
		sort.Strings(cn)
		for _, c := range cn {
			typ, _ := cols[c].(string)
			g, ok := legacyGenerators[typ]
			if !ok {
				return Schema{}, &ValidationError{Issues: []Issue{{Code: CodeUnknownGenerator, Path: tn + "." + c, Message: fmt.Sprintf("column type %q is not int, string, bool or float", typ)}}}
			}
			t.Columns = append(t.Columns, Column{Name: c, Generator: g})
		}
		s.Tables = append(s.Tables, t)
	}
	return s, nil
}
