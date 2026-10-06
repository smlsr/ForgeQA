package portstest

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"

// RecordingSuite runs the Recording conformance cases.
func RecordingSuite(t T, newRecording func() ports.Recording) {
	t.Helper()
	run(t, "start_mark_finish_returns_video_and_chapters", func(t T) {
		r := newRecording()
		fatalIf(t, r.Start(ctx(), "video"), "Start")
		fatalIf(t, r.Mark(ctx(), "login", "AC-1", "step-1"), "Mark")
		rec, err := r.Finish(ctx())
		fatalIf(t, err, "Finish")
		if rec.ObjectKey == "" || rec.ChaptersKey == "" || rec.Kind != "video" || rec.DurationMs < 0 {
			t.Errorf("Finish = %+v", rec)
		}
	})
	run(t, "mark_before_start_is_an_invalid_state", func(t T) {
		wantErr(t, newRecording().Mark(ctx(), "x", "AC-1", "s"), ports.ErrInvalidState, "Mark before Start")
	})
	run(t, "start_twice_is_an_invalid_state", func(t T) {
		r := newRecording()
		fatalIf(t, r.Start(ctx(), "video"), "Start")
		wantErr(t, r.Start(ctx(), "video"), ports.ErrInvalidState, "Start twice")
	})
	run(t, "finish_twice_is_closed", func(t T) {
		r := newRecording()
		fatalIf(t, r.Start(ctx(), "video"), "Start")
		_, err := r.Finish(ctx())
		fatalIf(t, err, "Finish")
		_, err = r.Finish(ctx())
		wantErr(t, err, ports.ErrClosed, "Finish twice")
	})
}
