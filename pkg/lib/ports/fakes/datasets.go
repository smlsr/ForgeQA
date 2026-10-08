package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Datasets generates rows from a math/rand source seeded with the request
// seed, walking tables and columns in sorted order, so a schema and seed always
// give the same rows and the same dataset id.
type Datasets struct {
	base
	sets map[string]common.GeneratedDataset
}

var _ ports.Datasets = (*Datasets)(nil)

// NewDatasets returns an empty generator.
func NewDatasets() *Datasets { return &Datasets{sets: map[string]common.GeneratedDataset{}} }

func rowCount(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, n >= 0
	case int64:
		return int(n), n >= 0
	case float64:
		return int(n), n >= 0 && n == float64(int(n))
	}
	return 0, false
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
	rng := rand.New(rand.NewSource(seed))
	names := make([]string, 0, len(tables))
	for n := range tables {
		names = append(names, n)
	}
	sort.Strings(names)
	rows := map[string][]map[string]any{}
	counts := map[string]int{}
	for _, name := range names {
		spec, _ := tables[name].(map[string]any)
		n, ok := rowCount(spec["rows"])
		cols, _ := spec["columns"].(map[string]any)
		if !ok || len(cols) == 0 {
			return common.GeneratedDataset{}, fmt.Errorf("%w: table %s needs rows and columns", ports.ErrInvalid, name)
		}
		colNames := make([]string, 0, len(cols))
		for c := range cols {
			colNames = append(colNames, c)
		}
		sort.Strings(colNames)
		for i := 0; i < n; i++ {
			row := map[string]any{}
			for _, c := range colNames {
				typ, _ := cols[c].(string)
				switch typ {
				case "int":
					row[c] = rng.Intn(1_000_000)
				case "string":
					row[c] = fmt.Sprintf("%s-%06d", c, rng.Intn(1_000_000))
				case "bool":
					row[c] = rng.Intn(2) == 1
				case "float":
					row[c] = float64(rng.Intn(1_000_000)) / 100
				default:
					return common.GeneratedDataset{}, fmt.Errorf("%w: column %s.%s has unknown type %q", ports.ErrInvalid, name, c, typ)
				}
			}
			rows[name] = append(rows[name], row)
		}
		if n == 0 {
			rows[name] = []map[string]any{}
		}
		counts[name] = n
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		return common.GeneratedDataset{}, fmt.Errorf("%w: schema is not JSON: %v", ports.ErrInvalid, err)
	}
	sum := sha256.Sum256(append(raw, byte(seed), byte(seed>>8), byte(seed>>16), byte(seed>>24)))
	fp := hex.EncodeToString(sum[:])
	ds := common.GeneratedDataset{
		Dataset: common.Dataset{ID: "01DS" + fp[:22], Version: 1, Schema: schema, Seed: seed, RowCounts: counts, Fingerprint: fp},
		Rows:    rows,
	}
	f.sets[ds.Dataset.ID] = ds
	return ds, nil
}

// Load implements ports.Datasets.
func (f *Datasets) Load(_ context.Context, id string) (common.GeneratedDataset, error) {
	unlock, err := f.begin("Load", id)
	if err != nil {
		return common.GeneratedDataset{}, err
	}
	defer unlock()
	ds, ok := f.sets[id]
	if !ok {
		return common.GeneratedDataset{}, fmt.Errorf("%w: dataset %s", ports.ErrNotFound, id)
	}
	return ds, nil
}
