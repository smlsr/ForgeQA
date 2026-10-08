package portstest

import (
	"reflect"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DatasetsSuite runs the Datasets conformance cases.
func DatasetsSuite(t T, newDatasets func() ports.Datasets) {
	t.Helper()
	schema := map[string]any{"tables": map[string]any{"users": map[string]any{"rows": 3, "columns": map[string]any{"id": "int", "name": "string", "active": "bool"}}}}
	run(t, "the_same_schema_and_seed_give_the_same_rows", func(t T) {
		d := newDatasets()
		a, err := d.Generate(ctx(), schema, 42)
		fatalIf(t, err, "Generate #1")
		b, err := d.Generate(ctx(), schema, 42)
		fatalIf(t, err, "Generate #2")
		if !reflect.DeepEqual(a.Rows, b.Rows) {
			t.Errorf("the same seed produced different rows")
		}
		if len(a.Rows["users"]) != 3 {
			t.Errorf("users has %d rows, want 3", len(a.Rows["users"]))
		}
		if a.Dataset.Seed != 42 {
			t.Errorf("Dataset.Seed = %d, want 42", a.Dataset.Seed)
		}
	})
	run(t, "load_returns_what_generate_made", func(t T) {
		d := newDatasets()
		a, err := d.Generate(ctx(), schema, 7)
		fatalIf(t, err, "Generate")
		if a.Dataset.ID == "" {
			t.Fatalf("Generate returned no dataset id")
		}
		b, err := d.Load(ctx(), a.Dataset.ID)
		fatalIf(t, err, "Load")
		if !reflect.DeepEqual(a.Rows, b.Rows) {
			t.Errorf("Load returned different rows")
		}
	})
	run(t, "load_of_an_unknown_id_is_not_found", func(t T) {
		_, err := newDatasets().Load(ctx(), "01NONE")
		wantErr(t, err, ports.ErrNotFound, "Load(unknown)")
	})
	run(t, "an_empty_schema_is_invalid", func(t T) {
		_, err := newDatasets().Generate(ctx(), map[string]any{}, 1)
		wantErr(t, err, ports.ErrInvalid, "Generate(empty)")
	})
}
