package portstest

import (
	"bytes"
	"io"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ObjectStoreSuite runs the ObjectStore conformance cases.
func ObjectStoreSuite(t T, newStore func() ports.ObjectStore) {
	t.Helper()
	put := func(t T, s ports.ObjectStore, key, body string) {
		t.Helper()
		info, err := s.Put(ctx(), key, bytes.NewReader([]byte(body)), int64(len(body)), "text/plain")
		fatalIf(t, err, "Put "+key)
		if info.Key != key || info.Size != int64(len(body)) {
			t.Fatalf("Put returned %+v for %q (%d bytes)", info, key, len(body))
		}
	}
	run(t, "put_get_round_trips", func(t T) {
		s := newStore()
		put(t, s, "qa/p/t/pass1/a.txt", "hello")
		rc, info, err := s.Get(ctx(), "qa/p/t/pass1/a.txt")
		fatalIf(t, err, "Get")
		defer func() { _ = rc.Close() }()
		b, err := io.ReadAll(rc)
		fatalIf(t, err, "ReadAll")
		if string(b) != "hello" || info.Size != 5 {
			t.Errorf("Get = %q (%+v)", b, info)
		}
	})
	run(t, "missing_key_is_not_found", func(t T) {
		s := newStore()
		_, _, err := s.Get(ctx(), "nope")
		wantErr(t, err, ports.ErrNotFound, "Get(missing)")
		_, err = s.Head(ctx(), "nope")
		wantErr(t, err, ports.ErrNotFound, "Head(missing)")
	})
	run(t, "head_describes_without_reading", func(t T) {
		s := newStore()
		put(t, s, "k/h", "abc")
		info, err := s.Head(ctx(), "k/h")
		fatalIf(t, err, "Head")
		if info.Size != 3 {
			t.Errorf("Head size = %d, want 3", info.Size)
		}
	})
	run(t, "delete_removes_and_missing_delete_is_not_an_error", func(t T) {
		s := newStore()
		put(t, s, "k/d", "x")
		fatalIf(t, s.Delete(ctx(), "k/d"), "Delete")
		_, err := s.Head(ctx(), "k/d")
		wantErr(t, err, ports.ErrNotFound, "Head after Delete")
		fatalIf(t, s.Delete(ctx(), "k/d"), "Delete again")
	})
	run(t, "list_pages_cover_every_key_under_the_prefix", func(t T) {
		s := newStore()
		for _, k := range []string{"l/1", "l/2", "l/3", "other/1"} {
			put(t, s, k, k)
		}
		seen := map[string]bool{}
		cursor := ""
		for i := 0; i < 20; i++ {
			page, err := s.List(ctx(), "l/", cursor)
			fatalIf(t, err, "List")
			for _, it := range page.Items {
				seen[it.Key] = true
			}
			if page.NextCursor == "" {
				break
			}
			cursor = page.NextCursor
		}
		if len(seen) != 3 || !seen["l/1"] || !seen["l/2"] || !seen["l/3"] {
			t.Errorf("List(l/) saw %v, want l/1 l/2 l/3", seen)
		}
	})
	run(t, "signed_url_is_not_empty", func(t T) {
		s := newStore()
		put(t, s, "k/s", "x")
		u, err := s.SignedURL(ctx(), "k/s", time.Minute)
		fatalIf(t, err, "SignedURL")
		if u == "" {
			t.Errorf("SignedURL is empty")
		}
	})
}
