package portstest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// BundleWriterSuite runs the BundleWriter conformance cases.
func BundleWriterSuite(t T, newWriter func() ports.BundleWriter) {
	t.Helper()
	const runID = "01RUN"
	names := func(b common.Bundle) []string {
		var out []string
		for _, f := range b.Files {
			out = append(out, f.Name)
		}
		return out
	}
	run(t, "put_file_is_indexed_with_hash_and_size", func(t T) {
		w := newWriter()
		body := []byte("evidence")
		f, err := w.PutFile(ctx(), runID, "evidence/log.txt", bytes.NewReader(body))
		fatalIf(t, err, "PutFile")
		sum := sha256.Sum256(body)
		if f.Name != "evidence/log.txt" || f.Bytes != 8 || f.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("PutFile = %+v", f)
		}
		idx, err := w.Index(ctx(), runID)
		fatalIf(t, err, "Index")
		if !contains(names(idx), "evidence/log.txt") || idx.RunID != runID {
			t.Errorf("Index = %+v", idx)
		}
	})
	run(t, "a_second_write_of_a_name_replaces_the_first", func(t T) {
		w := newWriter()
		_, err := w.PutFile(ctx(), runID, "a.txt", bytes.NewReader([]byte("one")))
		fatalIf(t, err, "PutFile #1")
		_, err = w.PutFile(ctx(), runID, "a.txt", bytes.NewReader([]byte("three")))
		fatalIf(t, err, "PutFile #2")
		idx, err := w.Index(ctx(), runID)
		fatalIf(t, err, "Index")
		if len(idx.Files) != 1 || idx.Files[0].Bytes != 5 {
			t.Errorf("Index = %+v, want one 5-byte file", idx.Files)
		}
	})
	run(t, "put_stage_requires_valid_json", func(t T) {
		w := newWriter()
		_, err := w.PutStage(ctx(), runID, "03-impact.json", json.RawMessage(`{"files":`))
		wantErr(t, err, ports.ErrInvalid, "PutStage(bad json)")
		f, err := w.PutStage(ctx(), runID, "03-impact.json", json.RawMessage(`{"files":[]}`))
		fatalIf(t, err, "PutStage")
		if f.Name != "03-impact.json" {
			t.Errorf("PutStage name = %q", f.Name)
		}
	})
	run(t, "index_is_sorted_by_name", func(t T) {
		w := newWriter()
		for _, n := range []string{"b.txt", "a.txt", "c.txt"} {
			_, err := w.PutFile(ctx(), runID, n, bytes.NewReader([]byte(n)))
			fatalIf(t, err, "PutFile "+n)
		}
		idx, err := w.Index(ctx(), runID)
		fatalIf(t, err, "Index")
		got := names(idx)
		if len(got) != 3 || got[0] != "a.txt" || got[1] != "b.txt" || got[2] != "c.txt" {
			t.Errorf("Index order = %v", got)
		}
	})
	run(t, "append_event_adds_the_events_file", func(t T) {
		w := newWriter()
		fatalIf(t, w.AppendEvent(ctx(), runID, common.BundleEvent{Type: "stage.completed", Data: map[string]any{"stage": "S01"}}), "AppendEvent")
		idx, err := w.Index(ctx(), runID)
		fatalIf(t, err, "Index")
		if !contains(names(idx), "events.jsonl") {
			t.Errorf("Index = %v, want events.jsonl", names(idx))
		}
	})
	run(t, "index_of_an_unknown_run_is_not_found", func(t T) {
		_, err := newWriter().Index(ctx(), "01NONE")
		wantErr(t, err, ports.ErrNotFound, "Index(unknown)")
	})
}
