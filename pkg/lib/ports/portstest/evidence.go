package portstest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// EvidenceSuite runs the Evidence conformance cases.
func EvidenceSuite(t T, newEvidence func() ports.Evidence) {
	t.Helper()
	run1 := common.Run{ID: "01RUN", ProjectID: "01PROJ", TicketRef: "ABC-1", Pass: 2}
	run(t, "save_records_hash_size_and_open_returns_the_bytes", func(t T) {
		e := newEvidence()
		body := []byte("screenshot bytes")
		ref, err := e.Save(ctx(), run1, "screenshot", "shot.png", bytes.NewReader(body))
		fatalIf(t, err, "Save")
		sum := sha256.Sum256(body)
		if ref.SHA256 != hex.EncodeToString(sum[:]) || ref.Bytes != int64(len(body)) || ref.Key == "" || ref.Kind != "screenshot" {
			t.Errorf("Save ref = %+v", ref)
		}
		rc, err := e.Open(ctx(), ref)
		fatalIf(t, err, "Open")
		defer func() { _ = rc.Close() }()
		got, err := io.ReadAll(rc)
		fatalIf(t, err, "ReadAll")
		if !bytes.Equal(got, body) {
			t.Errorf("Open returned %q", got)
		}
	})
	run(t, "open_unknown_ref_is_not_found", func(t T) {
		_, err := newEvidence().Open(ctx(), common.ArtifactRef{Key: "qa/none"})
		wantErr(t, err, ports.ErrNotFound, "Open(unknown)")
	})
	run(t, "key_names_the_project_ticket_and_pass", func(t T) {
		ref, err := newEvidence().Save(ctx(), run1, "log", "run.log", bytes.NewReader([]byte("x")))
		fatalIf(t, err, "Save")
		for _, part := range []string{"01PROJ", "ABC-1", "pass2", "run.log"} {
			if !containsText(ref.Key, part) {
				t.Errorf("key %q does not contain %q", ref.Key, part)
			}
		}
	})
	run(t, "manual_evidence_lives_under_its_own_key", func(t T) {
		e := newEvidence()
		auto, err := e.Save(ctx(), run1, "log", "same.txt", bytes.NewReader([]byte("a")))
		fatalIf(t, err, "Save")
		manual, err := e.SaveManual(ctx(), run1, "rev1", "ev1", "same.txt", bytes.NewReader([]byte("b")))
		fatalIf(t, err, "SaveManual")
		if manual.Key == auto.Key || !containsText(manual.Key, "manual") || !containsText(manual.Key, "rev1") || !containsText(manual.Key, "ev1") {
			t.Errorf("manual key %q vs run key %q", manual.Key, auto.Key)
		}
	})
}
