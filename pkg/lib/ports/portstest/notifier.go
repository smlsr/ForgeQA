package portstest

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"

// NotifierSuite runs the Notifier conformance cases.
func NotifierSuite(t T, newNotifier func() ports.Notifier) {
	t.Helper()
	run(t, "send_accepts_an_event_with_a_payload", func(t T) {
		fatalIf(t, newNotifier().Send(ctx(), "01PROJ", "run.completed", map[string]any{"ticket": "ABC-1", "overall": "pass"}), "Send")
	})
	run(t, "an_empty_event_is_invalid", func(t T) {
		wantErr(t, newNotifier().Send(ctx(), "01PROJ", "", nil), ports.ErrInvalid, "Send(no event)")
	})
}
