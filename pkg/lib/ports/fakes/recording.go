package fakes

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// webmHeader is the EBML magic that starts every WebM file; the fake's "video"
// is just this header.
var webmHeader = []byte{0x1A, 0x45, 0xDF, 0xA3}

type chapter struct{ label, ac, step string }

// Recording is a one-shot recorder: Start, Mark any number of times, Finish.
// When it has a store it writes a tiny webm and a vtt chapter file there.
type Recording struct {
	base
	store    ports.ObjectStore
	kind     string
	started  bool
	finished bool
	marks    []chapter
	recID    string
}

var _ ports.Recording = (*Recording)(nil)

// NewRecording returns a recorder that only returns keys.
func NewRecording() *Recording { return &Recording{} }

// WithStore makes Finish write the video and the chapters into store.
func (f *Recording) WithStore(store ports.ObjectStore) *Recording {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.store = store
	return f
}

// Start implements ports.Recording.
func (f *Recording) Start(_ context.Context, kind string) error {
	unlock, err := f.begin("Start", kind)
	if err != nil {
		return err
	}
	defer unlock()
	if f.started {
		return fmt.Errorf("%w: recording already started", ports.ErrInvalidState)
	}
	f.started, f.kind = true, kind
	f.recID = f.id()
	return nil
}

// Mark implements ports.Recording.
func (f *Recording) Mark(_ context.Context, label, ac, step string) error {
	unlock, err := f.begin("Mark", label, ac, step)
	if err != nil {
		return err
	}
	defer unlock()
	if f.finished {
		return fmt.Errorf("%w: recording finished", ports.ErrClosed)
	}
	if !f.started {
		return fmt.Errorf("%w: Mark before Start", ports.ErrInvalidState)
	}
	f.marks = append(f.marks, chapter{label, ac, step})
	return nil
}

// Finish implements ports.Recording.
func (f *Recording) Finish(ctx context.Context) (common.Recording, error) {
	unlock, err := f.begin("Finish")
	if err != nil {
		return common.Recording{}, err
	}
	defer unlock()
	if f.finished {
		return common.Recording{}, fmt.Errorf("%w: recording finished", ports.ErrClosed)
	}
	if !f.started {
		return common.Recording{}, fmt.Errorf("%w: Finish before Start", ports.ErrInvalidState)
	}
	f.finished = true
	rec := common.Recording{
		ID: f.recID, Kind: f.kind,
		ObjectKey:   "recordings/" + f.recID + ".webm",
		ChaptersKey: "recordings/" + f.recID + ".vtt",
		DurationMs:  int64(len(f.marks)+1) * 1000,
	}
	if f.store != nil {
		if _, err := f.store.Put(ctx, rec.ObjectKey, bytes.NewReader(webmHeader), int64(len(webmHeader)), "video/webm"); err != nil {
			return common.Recording{}, err
		}
		vtt := f.vtt()
		if _, err := f.store.Put(ctx, rec.ChaptersKey, strings.NewReader(vtt), int64(len(vtt)), "text/vtt"); err != nil {
			return common.Recording{}, err
		}
	}
	return rec, nil
}

func (f *Recording) vtt() string {
	var sb strings.Builder
	sb.WriteString("WEBVTT\n")
	for i, m := range f.marks {
		fmt.Fprintf(&sb, "\n%02d:%02d.000 --> %02d:%02d.000\n%s (%s, %s)\n", i/60, i%60, (i+1)/60, (i+1)%60, m.label, m.ac, m.step)
	}
	return sb.String()
}
