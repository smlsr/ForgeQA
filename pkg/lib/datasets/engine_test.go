package datasets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// seed42Fingerprint pins the rows of orders-baseline at seed 42 for generator
// version 1. If it changes, a generator, the RNG or a locale table changed:
// bump GeneratorVersion and update this value in the same change.
const seed42Fingerprint = "59fd8f68df7d820a0f1e5d1380fa07f105bb8896b5af6904ff46181e3adf4e17"

func TestDatasets_AC1_sameSeedIsByteIdentical(t *testing.T) {
	e := newEnv(t, "")
	schema := ordersBaseline(t)
	a, err := e.engine.Generate(ctx(), schema, 42, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.engine.Generate(ctx(), schema, 42, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Files[0].Content, b.Files[0].Content) {
		t.Errorf("two Generate calls gave different bytes")
	}
	if a.Manifest.Fingerprint == "" || a.Manifest.Fingerprint != b.Manifest.Fingerprint {
		t.Errorf("fingerprints %q and %q", a.Manifest.Fingerprint, b.Manifest.Fingerprint)
	}
	if a.Record.ID != b.Record.ID || a.Record.Version != 1 {
		t.Errorf("second Generate must return the stored version 1: %+v vs %+v", a.Record, b.Record)
	}

	// A fresh engine, store and catalog give the same bytes: nothing depends on state.
	fresh := newEnv(t, "")
	c, err := fresh.engine.Generate(ctx(), schema, 42, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Files[0].Content, c.Files[0].Content) || a.Manifest.Fingerprint != c.Manifest.Fingerprint {
		t.Errorf("a second process disagrees with the first")
	}
	if a.Manifest.Fingerprint != seed42Fingerprint {
		t.Errorf("fingerprint = %s, pinned %s", a.Manifest.Fingerprint, seed42Fingerprint)
	}
}

func TestDatasets_AC1_rowCountsAndRelations(t *testing.T) {
	e := newEnv(t, "")
	ds, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"customers": 50, "orders": 200, "refunds": 30} {
		if got := ds.Manifest.RowCounts[table]; got != want {
			t.Errorf("manifest rowCounts[%s] = %d, want %d", table, got, want)
		}
		if got := ds.Record.RowCounts[table]; got != want {
			t.Errorf("record rowCounts[%s] = %d, want %d", table, got, want)
		}
	}
	rows := canonical(t, ds.Files[0].Content)
	for table, want := range map[string]int{"customers": 50, "orders": 200, "refunds": 30} {
		if len(rows[table]) != want {
			t.Errorf("data.json has %d %s rows, want %d", len(rows[table]), table, want)
		}
	}
	customers := map[any]bool{}
	for _, r := range rows["customers"] {
		customers[r["id"]] = true
	}
	for i, r := range rows["orders"] {
		if !customers[r["customer_id"]] {
			t.Fatalf("orders[%d].customer_id %v is not a customers.id", i, r["customer_id"])
		}
	}
	orders := map[any]bool{}
	for _, r := range rows["orders"] {
		orders[r["id"]] = true
	}
	for i, r := range rows["refunds"] {
		if !orders[r["order_id"]] {
			t.Fatalf("refunds[%d].order_id %v is not an orders.id", i, r["order_id"])
		}
	}
	for _, r := range rows["customers"] {
		tok, _ := r["payment_token"].(string)
		if !strings.HasPrefix(tok, "tok_") {
			t.Fatalf("payment_token %v is not a masked token", r["payment_token"])
		}
	}
}

func TestDatasets_AC1_manifestIsStoredWithTheObject(t *testing.T) {
	e := newEnv(t, "qa/t1/p-hos")
	ds, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	dir := "qa/t1/p-hos/datasets/orders-baseline/v1/"
	if ds.Record.ObjectKey != dir+"data.json" {
		t.Errorf("ObjectKey = %q", ds.Record.ObjectKey)
	}
	rc, _, err := e.store.Get(ctx(), dir+ManifestFile)
	if err != nil {
		t.Fatalf("manifest not stored next to the data: %v", err)
	}
	var m Manifest
	if err := json.NewDecoder(rc).Decode(&m); err != nil {
		t.Fatal(err)
	}
	_ = rc.Close()
	if m.Name != "orders-baseline" || m.Version != 1 || m.Seed != 42 || m.SchemaHash != ordersBaseline(t).Hash() ||
		m.Fingerprint != ds.Record.Fingerprint || m.Generator != GeneratorVersion {
		t.Errorf("manifest = %+v", m)
	}
	if len(m.SchemaHash) != 64 || len(m.Fingerprint) != 64 {
		t.Errorf("hashes should be 64 hex characters: %q %q", m.SchemaHash, m.Fingerprint)
	}
	for _, fi := range m.Files {
		info, err := e.store.Head(ctx(), dir+fi.Name)
		if err != nil {
			t.Fatalf("manifest lists %s but it is not stored: %v", fi.Name, err)
		}
		if info.Size != fi.Size || info.SHA256 != fi.SHA256 {
			t.Errorf("%s: manifest says %d/%s, store has %d/%s", fi.Name, fi.Size, fi.SHA256, info.Size, info.SHA256)
		}
	}
	for _, name := range []string{"data.json", "customers.csv", "orders.csv", "refunds.csv", "schema.sql", "data.sql"} {
		if _, err := e.store.Head(ctx(), dir+name); err != nil {
			t.Errorf("%s not stored: %v", name, err)
		}
	}
	rec, err := e.catalog.Get(ctx(), testProject, ds.Record.ID)
	if err != nil {
		t.Fatalf("no qa_datasets row: %v", err)
	}
	if rec.Name != "orders-baseline" || rec.Version != 1 || rec.Seed != 42 || rec.Fingerprint != m.Fingerprint || rec.CreatedAt.IsZero() {
		t.Errorf("row = %+v", rec)
	}
}

func TestDatasets_AC2_regenerateMakesVersionTwo(t *testing.T) {
	e := newEnv(t, "")
	v1, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	v2, err := e.engine.Regenerate(ctx(), "orders-baseline", 43)
	if err != nil {
		t.Fatal(err)
	}
	if v2.Record.Version != 2 || v2.Record.Seed != 43 {
		t.Fatalf("v2 = %+v", v2.Record)
	}
	if v2.Manifest.Fingerprint == v1.Manifest.Fingerprint {
		t.Errorf("seed 43 produced the fingerprint of seed 42")
	}
	if v2.Manifest.SchemaHash != v1.Manifest.SchemaHash {
		t.Errorf("Regenerate changed the schema")
	}
	if v2.Record.ID == v1.Record.ID {
		t.Errorf("version 2 reuses the id of version 1")
	}

	rc, err := e.engine.Load(ctx(), v1.Record.ID)
	if err != nil {
		t.Fatalf("version 1 is no longer loadable: %v", err)
	}
	raw, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(raw, v1.Files[0].Content) {
		t.Errorf("version 1 changed after Regenerate")
	}
	rc, err = e.engine.Load(ctx(), v2.Record.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := io.ReadAll(rc)
	_ = rc.Close()
	if bytes.Equal(raw, raw2) {
		t.Errorf("both versions hold the same bytes")
	}
	versions, err := e.engine.Versions(ctx(), "orders-baseline")
	if err != nil || len(versions) != 2 || versions[0].Version != 1 || versions[1].Version != 2 {
		t.Errorf("Versions = %+v, %v", versions, err)
	}
	if _, err := e.store.Head(ctx(), "datasets/orders-baseline/v2/"+ManifestFile); err != nil {
		t.Errorf("version 2 manifest: %v", err)
	}

	again, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatJSON)
	if err != nil || again.Record.Version != 1 {
		t.Errorf("Generate with seed 42 after v2 = %+v, %v; want the stored version 1", again.Record, err)
	}
	if _, err := e.engine.Regenerate(ctx(), "no-such-dataset", 1); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Regenerate(unknown) = %v, want ErrNotFound", err)
	}
	if _, err := e.engine.Load(ctx(), "01NONE"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Load(unknown) = %v, want ErrNotFound", err)
	}
}

func TestDatasets_AC2_aChangedSchemaWithTheSameSeedIsANewVersion(t *testing.T) {
	e := newEnv(t, "")
	s := ordersBaseline(t)
	if _, err := e.engine.Generate(ctx(), s, 42, FormatJSON); err != nil {
		t.Fatal(err)
	}
	s.Tables[0].Rows = 51
	v2, err := e.engine.Generate(ctx(), s, 42, FormatJSON)
	if err != nil || v2.Record.Version != 2 || v2.Manifest.RowCounts["customers"] != 51 {
		t.Fatalf("v2 = %+v, %v", v2.Record, err)
	}
}

func TestDatasets_AC4_formatSelectsTheReturnedFiles(t *testing.T) {
	e := newEnv(t, "")
	for format, want := range map[Format][]string{
		FormatJSON: {"data.json"},
		FormatCSV:  {"customers.csv", "orders.csv", "refunds.csv"},
		FormatSQL:  {"schema.sql", "data.sql"},
	} {
		ds, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, format)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, f := range ds.Files {
			got[f.Name] = true
		}
		if len(got) != len(want) {
			t.Errorf("format %s returned %v, want %v", format, fileNames(ds.Files), want)
		}
		for _, w := range want {
			if !got[w] {
				t.Errorf("format %s is missing %s (got %v)", format, w, fileNames(ds.Files))
			}
		}
		if ds.Record.Version != 1 {
			t.Errorf("format %s made version %d: formats must share one version", format, ds.Record.Version)
		}
	}
	if _, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, "xml"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("format xml = %v, want ErrInvalid", err)
	}
}

func TestDatasets_AC5_aFormatFetchedLaterMatchesTheFirstRun(t *testing.T) {
	e := newEnv(t, "")
	first, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatSQL)
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatSQL)
	if err != nil {
		t.Fatal(err)
	}
	for i := range first.Files {
		if !bytes.Equal(first.Files[i].Content, second.Files[i].Content) {
			t.Errorf("%s differs between runs", first.Files[i].Name)
		}
	}
	rc, err := e.engine.Open(ctx(), first.Record.ID, "data.sql")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(raw, fileNamed(t, first.Files, "data.sql").Content) {
		t.Errorf("Open(data.sql) differs from the generated bytes")
	}
	for _, bad := range []string{"", "..", "../x", "a/b", `a\b`} {
		if _, err := e.engine.Open(ctx(), first.Record.ID, bad); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Open(%q) = %v, want ErrInvalid", bad, err)
		}
	}
	if _, err := e.engine.Open(ctx(), first.Record.ID, "nope.csv"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Open(nope.csv) = %v, want ErrNotFound", err)
	}
}

func TestDatasets_AC5_aRejectedSchemaStoresNothing(t *testing.T) {
	e := newEnv(t, "")
	s := tbl(5, Column{Name: "card_number", Generator: "text"})
	if _, err := e.engine.Generate(ctx(), s, 1, FormatJSON); !HasCode(err, CodePIIColumn) {
		t.Fatalf("err = %v", err)
	}
	versions, _ := e.engine.Versions(ctx(), "probe")
	if len(versions) != 0 {
		t.Errorf("a rejected schema left rows: %+v", versions)
	}
}

type failingStore struct {
	*fakes.ObjectStore
	failKey string
}

func (f failingStore) Put(c context.Context, key string, r io.Reader, size int64, ct string) (common.ObjectInfo, error) {
	if strings.HasSuffix(key, f.failKey) {
		return common.ObjectInfo{}, errors.New("disk full")
	}
	return f.ObjectStore.Put(c, key, r, size, ct)
}

func TestDatasets_AC5_aFailedWriteReleasesTheVersion(t *testing.T) {
	cat := NewMemoryCatalog()
	store := failingStore{ObjectStore: fakes.NewObjectStore(), failKey: "orders.csv"}
	e, err := New(Config{ProjectID: testProject, Store: store, Catalog: cat})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Generate(ctx(), ordersBaseline(t), 42, FormatJSON); err == nil {
		t.Fatal("Generate succeeded with a failing store")
	}
	if rows, _ := cat.List(ctx(), testProject, "orders-baseline"); len(rows) != 0 {
		t.Errorf("a failed write left the catalog row: %+v", rows)
	}
	store.failKey = "never"
	e, _ = New(Config{ProjectID: testProject, Store: store, Catalog: cat})
	ds, err := e.Generate(ctx(), ordersBaseline(t), 42, FormatJSON)
	if err != nil || ds.Record.Version != 1 {
		t.Fatalf("retry = %+v, %v; want version 1", ds.Record, err)
	}
}

func TestDatasets_AC5_aMissingObjectIsWrittenAgain(t *testing.T) {
	e := newEnv(t, "")
	first, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data.json", ManifestFile} {
		if err := e.store.Delete(ctx(), "datasets/orders-baseline/v1/"+name); err != nil {
			t.Fatal(err)
		}
	}
	again, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatJSON)
	if err != nil {
		t.Fatalf("Generate after a lost object: %v", err)
	}
	if again.Record.ID != first.Record.ID || !bytes.Equal(again.Files[0].Content, first.Files[0].Content) {
		t.Errorf("the repaired version differs from the original")
	}
}

func TestDatasets_AC5_concurrentGeneratesNeverCollide(t *testing.T) {
	e := newEnv(t, "")
	var wg sync.WaitGroup
	versions := make([]int, 8)
	for i := range versions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ds, err := e.engine.Generate(ctx(), ordersBaseline(t), int64(100+i), FormatJSON)
			if err != nil {
				t.Errorf("Generate(%d): %v", 100+i, err)
				return
			}
			versions[i] = ds.Record.Version
		}()
	}
	wg.Wait()
	seen := map[int]bool{}
	for _, v := range versions {
		if v < 1 || v > 8 || seen[v] {
			t.Fatalf("versions %v are not 1..8 once each", versions)
		}
		seen[v] = true
	}
}

func TestDatasets_AC5_configNeedsItsParts(t *testing.T) {
	for _, c := range []Config{{}, {ProjectID: "p"}, {ProjectID: "p", Store: fakes.NewObjectStore()}} {
		if _, err := New(c); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("New(%+v) = %v, want ErrInvalid", c, err)
		}
	}
}

func TestDatasets_AC5_defaultRowsComeFromConfig(t *testing.T) {
	store, cat := fakes.NewObjectStore(), NewMemoryCatalog()
	e, err := New(Config{ProjectID: testProject, Store: store, Catalog: cat, DefaultRows: 7})
	if err != nil {
		t.Fatal(err)
	}
	ds, err := e.Generate(ctx(), tbl(0, Column{Name: "c", Generator: "int"}), 1, FormatJSON)
	if err != nil || ds.Manifest.RowCounts["t"] != 7 {
		t.Fatalf("rowCounts = %v, %v; want 7", ds.Manifest.RowCounts, err)
	}
	plain := newEnv(t, "")
	ds, err = plain.engine.Generate(ctx(), tbl(0, Column{Name: "c", Generator: "int"}), 1, FormatJSON)
	if err != nil || ds.Manifest.RowCounts["t"] != DefaultRows {
		t.Fatalf("rowCounts = %v, %v; want %d", ds.Manifest.RowCounts, err, DefaultRows)
	}
}

func TestDatasets_AC5_otherProjectsDoNotSeeTheDataset(t *testing.T) {
	e := newEnv(t, "")
	ds, err := e.engine.Generate(ctx(), ordersBaseline(t), 42, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := New(Config{ProjectID: "p-other", Store: e.store, Catalog: e.catalog})
	if _, err := other.Load(ctx(), ds.Record.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Load from another project = %v, want ErrNotFound", err)
	}
}
