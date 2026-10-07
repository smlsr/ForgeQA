package reports_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/reports"
)

// countingWriter keeps no bytes. It records how big each write is and how many
// rows the source had produced when the first write arrived.
type countingWriter struct {
	src                *genRows
	writes, bytes, max int
	producedAtFirst    int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	if w.writes == 0 {
		w.producedAtFirst = w.src.produced
	}
	w.writes++
	w.bytes += len(p)
	if len(p) > w.max {
		w.max = len(p)
	}
	return len(p), nil
}

func TestReports_AC4_CSVStreamsTenThousandRowsWithBoundedMemory(t *testing.T) {
	cols, err := reports.Columns(reports.TableRuns)
	if err != nil {
		t.Fatal(err)
	}
	src := &genRows{n: 10_000, cols: len(cols)}
	w := &countingWriter{src: src}
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, src)

	n, err := e.CSV(context.Background(), w, proj, reports.TableRuns, nil)
	if err != nil {
		t.Fatalf("CSV: %v", err)
	}
	if n != 10_000 || src.produced != 10_000 {
		t.Fatalf("wrote %d rows, source produced %d, want 10000", n, src.produced)
	}
	if w.writes < 10 {
		t.Errorf("%d writes for %d bytes: the export was not streamed", w.writes, w.bytes)
	}
	if w.max > 64<<10 {
		t.Errorf("largest single write is %d bytes, want at most 64 KiB", w.max)
	}
	if w.producedAtFirst > 2_000 {
		t.Errorf("first write came after %d rows were pulled: the export buffered the table", w.producedAtFirst)
	}
}

func TestReports_AC4_CSVHeaderMatchesTheAPIListFields(t *testing.T) {
	raw, err := os.ReadFile("../../../api/openapi/forge-qa.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `yaml:"properties"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	// List endpoint item schema per table.
	for table, schema := range map[reports.Table]string{reports.TableRuns: "Run", reports.TableQueue: "ManualItem", reports.TableLibrary: "TestAsset"} {
		cols, err := reports.Columns(table)
		if err != nil {
			t.Fatal(err)
		}
		props := doc.Components.Schemas[schema].Properties
		if len(props) == 0 {
			t.Fatalf("schema %s not found in forge-qa.yaml", schema)
		}
		if len(cols) != len(props) {
			t.Errorf("%s header %v has %d columns, schema %s has %d fields", table, cols, len(cols), schema, len(props))
		}
		for _, c := range cols {
			if _, ok := props[c]; !ok {
				t.Errorf("%s column %q is not a field of %s", table, c, schema)
			}
		}
	}
}

func TestReports_AC4_CSVWritesHeaderFirstAndQuotesCells(t *testing.T) {
	rows := &sliceRows{rows: [][]string{
		{"q1", "r1", "pending", `2026-09-01T00:00:00Z`},
		{"q2", "r,2", `say "hi"`, "multi\nline"},
	}}
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, rows)
	var buf bytes.Buffer
	n, err := e.CSV(context.Background(), &buf, proj, reports.TableQueue, nil)
	if err != nil || n != 2 {
		t.Fatalf("CSV = %d, %v", n, err)
	}
	recs, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("output is not valid CSV: %v\n%s", err, buf.String())
	}
	if strings.Join(recs[0], ",") != "id,runId,state,slaDueAt" || len(recs) != 3 {
		t.Errorf("records = %v", recs)
	}
	if recs[2][1] != "r,2" || recs[2][2] != `say "hi"` || recs[2][3] != "multi\nline" {
		t.Errorf("cells did not round-trip: %v", recs[2])
	}
}

func TestReports_AC4_CSVNeutralisesSpreadsheetFormulas(t *testing.T) {
	rows := &sliceRows{rows: [][]string{{"=1+1", "+cmd", "-5", "@SUM(A1)"}, {"-x", "12.5", "", "\tTAB"}}}
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, rows)
	var buf bytes.Buffer
	if _, err := e.CSV(context.Background(), &buf, proj, reports.TableQueue, nil); err != nil {
		t.Fatal(err)
	}
	recs, _ := csv.NewReader(&buf).ReadAll()
	want1 := []string{"'=1+1", "'+cmd", "-5", "'@SUM(A1)"}
	want2 := []string{"'-x", "12.5", "", "'\tTAB"}
	if strings.Join(recs[1], "|") != strings.Join(want1, "|") || strings.Join(recs[2], "|") != strings.Join(want2, "|") {
		t.Errorf("records = %q", recs)
	}
}

func TestReports_AC4_CSVRejectsBadRequests(t *testing.T) {
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, &sliceRows{})
	var buf bytes.Buffer
	for name, call := range map[string]func() error{
		"unknown table": func() error { _, err := e.CSV(context.Background(), &buf, proj, "secrets", nil); return err },
		"unknown filter": func() error {
			_, err := e.CSV(context.Background(), &buf, proj, reports.TableRuns, reports.Filters{"color": "red"})
			return err
		},
		"no project": func() error { _, err := e.CSV(context.Background(), &buf, "", reports.TableRuns, nil); return err },
	} {
		if err := call(); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if buf.Len() != 0 {
		t.Errorf("a rejected request wrote %d bytes", buf.Len())
	}
	if _, err := newEngine(t, &fakeSource{}, newMemStore(), nil, nil).CSV(context.Background(), &buf, proj, reports.TableRuns, nil); err == nil {
		t.Error("CSV without a RowSource succeeded")
	}
	if _, err := newEngine(t, &fakeSource{}, newMemStore(), nil, failingRows{errBoom}).CSV(context.Background(), &buf, proj, reports.TableRuns, nil); !errors.Is(err, errBoom) {
		t.Errorf("open error = %v", err)
	}
}

func TestReports_AC4_CSVStopsOnAWrongWidthRowAndOnSourceErrors(t *testing.T) {
	var buf bytes.Buffer
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, &sliceRows{rows: [][]string{{"only", "two"}}})
	if _, err := e.CSV(context.Background(), &buf, proj, reports.TableQueue, nil); err == nil || !strings.Contains(err.Error(), "2 cells") {
		t.Errorf("wrong width = %v", err)
	}
	e = newEngine(t, &fakeSource{}, newMemStore(), nil, &sliceRows{rows: [][]string{{"a", "b", "c", "d"}}, failAfter: 1})
	n, err := e.CSV(context.Background(), &buf, proj, reports.TableQueue, nil)
	if !errors.Is(err, errBoom) || n != 1 {
		t.Errorf("source failure = %d rows, %v", n, err)
	}
}

func TestReports_AC5_ColumnsAndFilters(t *testing.T) {
	tables := reports.Tables()
	if len(tables) != 6 {
		t.Fatalf("tables = %v, want runs ledger queue library inventory audit", tables)
	}
	for _, tb := range tables {
		cols, err := reports.Columns(tb)
		if err != nil || len(cols) == 0 {
			t.Errorf("Columns(%s) = %v, %v", tb, cols, err)
		}
		cols[0] = "mutated"
		if again, _ := reports.Columns(tb); again[0] == "mutated" {
			t.Errorf("Columns(%s) hands out its own slice", tb)
		}
	}
	if err := reports.ValidateFilters(reports.TableRuns, reports.Filters{"status": "pass", "from": "2026-09-01"}); err != nil {
		t.Errorf("ValidateFilters = %v", err)
	}
	if _, err := reports.Columns("nope"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Columns(nope) = %v", err)
	}
}

type sliceRows struct {
	rows      [][]string
	i         int
	failAfter int
}

func (s *sliceRows) Rows(context.Context, string, reports.Table, reports.Filters) (reports.RowIterator, error) {
	return s, nil
}

func (s *sliceRows) Next(context.Context) ([]string, bool, error) {
	if s.failAfter > 0 && s.i >= s.failAfter {
		return nil, false, errBoom
	}
	if s.i >= len(s.rows) {
		return nil, false, nil
	}
	s.i++
	return s.rows[s.i-1], true, nil
}

func (s *sliceRows) Close() error { return nil }

func TestReports_AC4_CSVStopsWhenTheContextIsCancelled(t *testing.T) {
	src := &genRows{n: 10_000, cols: 4}
	e := newEngine(t, &fakeSource{}, newMemStore(), nil, src)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	n, err := e.CSV(ctx, &buf, proj, reports.TableQueue, nil)
	if !errors.Is(err, context.Canceled) || n >= 10_000 || src.produced >= 10_000 {
		t.Errorf("CSV on a cancelled context = %d rows, %v; want it to stop early", n, err)
	}
}
