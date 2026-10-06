package fakes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// EventsFile is the name of the event log inside every bundle.
const EventsFile = "events.jsonl"

// BundleWriter keeps bundle files in memory.
type BundleWriter struct {
	base
	files map[string]map[string][]byte
}

var _ ports.BundleWriter = (*BundleWriter)(nil)

// NewBundleWriter returns an empty writer.
func NewBundleWriter() *BundleWriter { return &BundleWriter{files: map[string]map[string][]byte{}} }

func (f *BundleWriter) put(runID, name string, data []byte) common.BundleFile {
	if f.files[runID] == nil {
		f.files[runID] = map[string][]byte{}
	}
	f.files[runID][name] = data
	sum := sha256.Sum256(data)
	return common.BundleFile{Name: name, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(data))}
}

// File returns the bytes stored under name, for assertions in a test.
func (f *BundleWriter) File(runID, name string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.files[runID][name]
	return append([]byte(nil), data...), ok
}

// PutStage implements ports.BundleWriter.
func (f *BundleWriter) PutStage(_ context.Context, runID, name string, output json.RawMessage) (common.BundleFile, error) {
	unlock, err := f.begin("PutStage", runID, name)
	if err != nil {
		return common.BundleFile{}, err
	}
	defer unlock()
	if !json.Valid(output) {
		return common.BundleFile{}, fmt.Errorf("%w: stage output %s is not valid JSON", ports.ErrInvalid, name)
	}
	return f.put(runID, name, append([]byte(nil), output...)), nil
}

// PutFile implements ports.BundleWriter.
func (f *BundleWriter) PutFile(_ context.Context, runID, name string, r io.Reader) (common.BundleFile, error) {
	unlock, err := f.begin("PutFile", runID, name)
	if err != nil {
		return common.BundleFile{}, err
	}
	defer unlock()
	data, err := io.ReadAll(r)
	if err != nil {
		return common.BundleFile{}, err
	}
	return f.put(runID, name, data), nil
}

// AppendEvent implements ports.BundleWriter.
func (f *BundleWriter) AppendEvent(_ context.Context, runID string, event common.BundleEvent) error {
	unlock, err := f.begin("AppendEvent", runID, event.Type)
	if err != nil {
		return err
	}
	defer unlock()
	if event.At == nil {
		ts := f.now()
		event.At = &ts
	}
	line, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("%w: event is not JSON: %v", ports.ErrInvalid, err)
	}
	log := bytes.Clone(f.files[runID][EventsFile])
	f.put(runID, EventsFile, append(append(log, line...), '\n'))
	return nil
}

// Index implements ports.BundleWriter.
func (f *BundleWriter) Index(_ context.Context, runID string) (common.Bundle, error) {
	unlock, err := f.begin("Index", runID)
	if err != nil {
		return common.Bundle{}, err
	}
	defer unlock()
	files, ok := f.files[runID]
	if !ok {
		return common.Bundle{}, fmt.Errorf("%w: bundle %s", ports.ErrNotFound, runID)
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	b := common.Bundle{RunID: runID}
	for _, n := range names {
		sum := sha256.Sum256(files[n])
		b.Files = append(b.Files, common.BundleFile{Name: n, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(files[n]))})
	}
	return b, nil
}
