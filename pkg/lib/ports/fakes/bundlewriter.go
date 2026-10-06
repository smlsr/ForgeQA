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
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// EventsFile is the bundle file AppendEvent writes to.
const EventsFile = "events.jsonl"

// BundleWriter keeps each run's files in memory.
type BundleWriter struct {
	base
	runs map[string]map[string][]byte
}

var _ ports.BundleWriter = (*BundleWriter)(nil)

// NewBundleWriter returns a writer with no bundles.
func NewBundleWriter() *BundleWriter { return &BundleWriter{runs: map[string]map[string][]byte{}} }

// File returns the bytes of one bundle file.
func (f *BundleWriter) File(runID, name string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.runs[runID][name]
	return append([]byte(nil), b...), ok
}

func (f *BundleWriter) put(runID, name string, data []byte) (common.BundleFile, error) {
	if runID == "" || name == "" || strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
		return common.BundleFile{}, fmt.Errorf("%w: run id and a relative file name are required", ports.ErrInvalid)
	}
	if f.runs[runID] == nil {
		f.runs[runID] = map[string][]byte{}
	}
	f.runs[runID][name] = data
	sum := sha256.Sum256(data)
	return common.BundleFile{Name: name, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(data))}, nil
}

// PutStage implements ports.BundleWriter.
func (f *BundleWriter) PutStage(_ context.Context, runID, name string, output json.RawMessage) (common.BundleFile, error) {
	unlock, err := f.begin("PutStage", runID, name)
	if err != nil {
		return common.BundleFile{}, err
	}
	defer unlock()
	if !json.Valid(output) {
		return common.BundleFile{}, fmt.Errorf("%w: stage output is not valid JSON", ports.ErrInvalid)
	}
	return f.put(runID, name, append([]byte(nil), output...))
}

// PutFile implements ports.BundleWriter.
func (f *BundleWriter) PutFile(_ context.Context, runID, name string, r io.Reader) (common.BundleFile, error) {
	unlock, err := f.begin("PutFile", runID, name)
	if err != nil {
		return common.BundleFile{}, err
	}
	defer unlock()
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		return common.BundleFile{}, err
	}
	return f.put(runID, name, buf.Bytes())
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
		return fmt.Errorf("%w: event: %v", ports.ErrInvalid, err)
	}
	_, err = f.put(runID, EventsFile, append(append([]byte(nil), f.runs[runID][EventsFile]...), append(line, '\n')...))
	return err
}

// Index implements ports.BundleWriter.
func (f *BundleWriter) Index(_ context.Context, runID string) (common.Bundle, error) {
	unlock, err := f.begin("Index", runID)
	if err != nil {
		return common.Bundle{}, err
	}
	defer unlock()
	files, ok := f.runs[runID]
	if !ok {
		return common.Bundle{}, fmt.Errorf("%w: bundle for run %s", ports.ErrNotFound, runID)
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
