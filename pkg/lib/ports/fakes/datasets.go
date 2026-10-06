package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Datasets generates rows from a schema of the form
// {"tables": {"<table>": {"rows": N, "columns": {"<column>": "int|string|bool|float"}}}}.
// A value is a pure function of seed, table, column and row index, and the same
// schema and seed return the stored dataset with the same id.
type Datasets struct {
	base
	byID map[string]common.GeneratedDataset
	byFP map[string]string
}

var _ ports.Datasets = (*Datasets)(nil)

// NewDatasets returns an empty generator.
func NewDatasets() *Datasets {
	return &Datasets{byID: map[string]common.GeneratedDataset{}, byFP: map[string]string{}}
}

func sample(seed int64, table, column string, row int) uint64 {
	h := fnv.New64a()
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(seed))
	h.Write(b[:])
	h.Write([]byte(table + "\x00" + column + "\x00"))
	binary.LittleEndian.PutUint64(b[:], uint64(row))
	h.Write(b[:])
	return h.Sum64()
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

func cloneRows(in map[string][]map[string]any) map[string][]map[string]any {
	out := make(map[string][]map[string]any, len(in))
	for t, rows := range in {
		cp := make([]map[string]any, len(rows))
		for i, r := range rows {
			m := make(map[string]any, len(r))
			for k, v := range r {
				m[k] = v
			}
			cp[i] = m
		}
		out[t] = cp
	}
	return out
}

// Generate implements ports.Datasets.
func (f *Datasets) Generate(_ context.Context, schema map[string]any, seed int64) (common.GeneratedDataset, error) {
	unlock, err := f.begin("Generate", fmt.Sprint(seed))
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	defer unlock()
	tables, _ := schema["tables"].(map[string]any)
	if len(tables) == 0 {
		return common.GeneratedDataset{}, fmt.Errorf("%w: schema has no tables", ports.ErrInvalid)
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		return common.GeneratedDataset{}, fmt.Errorf("%w: schema: %v", ports.ErrInvalid, err)
	}
	sum := sha256.Sum256(append(raw, []byte(fmt.Sprint(seed))...))
	fp := hex.EncodeToString(sum[:])
	if id, ok := f.byFP[fp]; ok {
		ds := f.byID[id]
		return common.GeneratedDataset{Dataset: ds.Dataset, Rows: cloneRows(ds.Rows)}, nil
	}
	names := make([]string, 0, len(tables))
	for n := range tables {
		names = append(names, n)
	}
	sort.Strings(names)
	rows := map[string][]map[string]any{}
	counts := map[string]int{}
	for _, tname := range names {
		def, _ := tables[tname].(map[string]any)
		n, ok := asInt(def["rows"])
		cols, _ := def["columns"].(map[string]any)
		if !ok || n < 0 || len(cols) == 0 {
			return common.GeneratedDataset{}, fmt.Errorf("%w: table %s needs rows and columns", ports.ErrInvalid, tname)
		}
		for i := 0; i < n; i++ {
			row := map[string]any{}
			for cname, ct := range cols {
				s := sample(seed, tname, cname, i)
				switch ct {
				case "int":
					row[cname] = int64(s % 1000)
				case "string":
					row[cname] = fmt.Sprintf("s-%04x", s&0xffff)
				case "bool":
					row[cname] = s&1 == 1
				case "float":
					row[cname] = float64(s%10000) / 100
				default:
					return common.GeneratedDataset{}, fmt.Errorf("%w: column %s.%s has unknown type %v", ports.ErrInvalid, tname, cname, ct)
				}
			}
			rows[tname] = append(rows[tname], row)
		}
		counts[tname] = n
	}
	ts := f.now()
	ds := common.Dataset{ID: f.id(), Name: "fake-dataset", Version: 1, Schema: schema, Seed: seed, RowCounts: counts, ObjectKey: "datasets/" + fp[:12] + ".json", Fingerprint: fp, CreatedAt: &ts}
	stored := common.GeneratedDataset{Dataset: ds, Rows: rows}
	f.byID[ds.ID], f.byFP[fp] = stored, ds.ID
	return common.GeneratedDataset{Dataset: ds, Rows: cloneRows(rows)}, nil
}

// Load implements ports.Datasets.
func (f *Datasets) Load(_ context.Context, id string) (common.GeneratedDataset, error) {
	unlock, err := f.begin("Load", id)
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	defer unlock()
	ds, ok := f.byID[id]
	if !ok {
		return common.GeneratedDataset{}, fmt.Errorf("%w: dataset %s", ports.ErrNotFound, id)
	}
	return common.GeneratedDataset{Dataset: ds.Dataset, Rows: cloneRows(ds.Rows)}, nil
}
