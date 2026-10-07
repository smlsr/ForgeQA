package objstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

var bg = context.Background()

// patternReader yields n deterministic bytes without holding them.
type patternReader struct{ left int64 }

func (p *patternReader) Read(b []byte) (int, error) {
	if p.left <= 0 {
		return 0, io.EOF
	}
	if int64(len(b)) > p.left {
		b = b[:p.left]
	}
	for i := range b {
		b[i] = byte((p.left + int64(i)) * 31)
	}
	p.left -= int64(len(b))
	return len(b), nil
}

func patternDigest(n int64) string {
	h := sha256.New()
	_, _ = io.Copy(h, &patternReader{left: n})
	return hex.EncodeToString(h.Sum(nil))
}

func testFS(t *testing.T, opts ...func(*FSConfig)) *FS {
	t.Helper()
	cfg := FSConfig{Root: t.TempDir(), SignKey: []byte("k-0123456789abcdef")}
	for _, o := range opts {
		o(&cfg)
	}
	s, err := NewFS(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func testS3(t *testing.T, fake *fakeS3, pageSize int) *S3 {
	t.Helper()
	s, err := NewS3(bg, S3Config{Endpoint: fake.srv.URL, Bucket: fake.bucket, AccessKey: "ak", SecretKey: "sk", PageSize: pageSize})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func put(t *testing.T, s Store, key, body string) Object {
	t.Helper()
	info, err := s.Put(bg, key, strings.NewReader(body), int64(len(body)), "")
	if err != nil {
		t.Fatalf("Put %s: %v", key, err)
	}
	return info
}

func readAll(t *testing.T, s Store, key string) ([]byte, Object) {
	t.Helper()
	rc, info, err := s.Get(bg, key)
	if err != nil {
		t.Fatalf("Get %s: %v", key, err)
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b, info
}

// listAll walks every page and returns the keys in the order the store gave them.
func listAll(t *testing.T, s Store, prefix string) (keys []string, pages int) {
	t.Helper()
	cursor := ""
	for i := 0; i < 100; i++ {
		page, err := s.List(bg, prefix, cursor)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		pages++
		for _, it := range page.Items {
			keys = append(keys, it.Key)
		}
		if page.NextCursor == "" {
			return keys, pages
		}
		cursor = page.NextCursor
	}
	t.Fatal("List did not end")
	return nil, 0
}

func wantKeys(t *testing.T, s Store, prefix string, pageSize int, want []string) {
	t.Helper()
	got, pages := listAll(t, s, prefix)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("List(%q) = %v, want %v", prefix, got, want)
	}
	if wantPages := max(1, (len(want)+pageSize-1)/pageSize); pages != wantPages {
		t.Errorf("List(%q) took %d pages, want %d", prefix, pages, wantPages)
	}
}

func TestObjstore_AC5_conformanceSuiteRunsOnEveryStore(t *testing.T) {
	t.Run("fs", func(t *testing.T) {
		portstest.ObjectStoreSuite(t, func() ports.ObjectStore { return testFS(t) })
	})
	t.Run("s3", func(t *testing.T) {
		portstest.ObjectStoreSuite(t, func() ports.ObjectStore { return testS3(t, newFakeS3(t, "ev", false), 2) })
	})
	t.Run("gcs", func(t *testing.T) {
		portstest.ObjectStoreSuite(t, func() ports.ObjectStore { return newGCS(newFakeGCS(), 2) })
	})
}

func TestObjstore_AC5_keyScheme(t *testing.T) {
	good := []string{"qa/t1/p-hos/HOS-1/pass1/junit.xml", "a", "a/b/c.txt", "qa/t1/p/T/pass2/manual/rev/ev/shot 1.png"}
	bad := []string{"", "/abs", "a//b", "a/./b", "a/../b", "../x", "a/", "a\\b", "a\x00b", "a\nb", strings.Repeat("k", MaxKeyLen+1)}
	for _, k := range good {
		if err := ValidKey(k); err != nil {
			t.Errorf("ValidKey(%q) = %v, want nil", k, err)
		}
	}
	for _, k := range bad {
		if err := ValidKey(k); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("ValidKey(%q) = %v, want ErrInvalid", k, err)
		}
	}
	stores := map[string]Store{
		"fs":  testFS(t),
		"s3":  testS3(t, newFakeS3(t, "ev", false), 0),
		"gcs": newGCS(newFakeGCS(), 0),
	}
	for name, s := range stores {
		if _, err := s.Put(bg, "../escape", strings.NewReader("x"), 1, ""); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: Put(../escape) = %v, want ErrInvalid", name, err)
		}
		if _, _, err := s.Get(bg, "../escape"); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("%s: Get(../escape) = %v, want ErrNotFound", name, err)
		}
		if _, err := s.Put(bg, "k/size", strings.NewReader("abc"), 5, ""); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: Put with a wrong size = %v, want ErrInvalid", name, err)
		}
		if _, err := s.Head(bg, "k/size"); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("%s: an object with a wrong declared size was kept: %v", name, err)
		}
	}
}

func TestObjstore_AC5_contentTypeAllowList(t *testing.T) {
	cases := map[string]string{
		"junit.xml": "application/xml", "a.json": "application/json", "v.mp4": "video/mp4", "v.webm": "video/webm",
		"s.png": "image/png", "s.JPG": "image/jpeg", "s.jpeg": "image/jpeg", "c.wav": "audio/wav", "n.txt": "text/plain; charset=utf-8",
		"run.log": "text/plain; charset=utf-8", "b.zip": "application/zip", "c.vtt": "text/vtt; charset=utf-8", "r.html": "text/html; charset=utf-8",
		"a.exe": DefaultContentType, "noext": DefaultContentType, "x.svg": DefaultContentType,
	}
	for name, want := range cases {
		if got := ContentType(name); got != want {
			t.Errorf("ContentType(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestObjstore_AC5_streamingDigestMatchesOnEveryStore(t *testing.T) {
	const size = 12<<20 + 345
	want := patternDigest(size)
	stores := map[string]func(t *testing.T) Store{
		"fs":  func(t *testing.T) Store { return testFS(t) },
		"s3":  func(t *testing.T) Store { return testS3(t, newFakeS3(t, "ev", false), 0) },
		"gcs": func(t *testing.T) Store { return newGCS(newFakeGCS(), 0) },
	}
	for name, mk := range stores {
		t.Run(name, func(t *testing.T) {
			s := mk(t)
			info, err := s.Put(bg, "qa/t1/p/T/pass1/big.zip", &patternReader{left: size}, -1, "")
			if err != nil {
				t.Fatal(err)
			}
			if info.Size != size || info.SHA256 != want || info.ContentType != "application/zip" {
				t.Errorf("Put = %+v, want size %d sha %s application/zip", info, size, want)
			}
			rc, got, err := s.Get(bg, info.Key)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = rc.Close() }()
			h := sha256.New()
			n, err := io.Copy(h, rc)
			if err != nil || n != size || hex.EncodeToString(h.Sum(nil)) != want || got.Size != size {
				t.Errorf("read back %d bytes (info %d), digest %x, err %v", n, got.Size, h.Sum(nil), err)
			}
		})
	}
}

func TestObjstore_AC5_s3UploadsInPartsAndKeepsMemoryFlat(t *testing.T) {
	const size = 60 << 20
	fake := newFakeS3(t, "ev", true)
	s := testS3(t, fake, 0)

	runtime.GC()
	var base, peak runtime.MemStats
	runtime.ReadMemStats(&base)
	peak = base
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		var m runtime.MemStats
		for {
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
				runtime.ReadMemStats(&m)
				if m.HeapAlloc > peak.HeapAlloc {
					peak = m
				}
			}
		}
	}()
	info, err := s.Put(bg, "qa/t1/p/T/pass1/big.bin", &patternReader{left: size}, size, "")
	close(stop)
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if info.SHA256 != patternDigest(size) || info.Size != size {
		t.Errorf("Put = %+v", info)
	}
	obj, ok := fake.object("qa/t1/p/T/pass1/big.bin")
	if !ok || obj.size != size || obj.sha != info.SHA256 {
		t.Errorf("the server holds %+v (found %v)", obj, ok)
	}
	if fake.parts != 12 || fake.puts != 0 {
		t.Errorf("served %d parts and %d single puts, want 12 parts (5 MiB each) and none", fake.parts, fake.puts)
	}
	if grown := int64(peak.HeapAlloc) - int64(base.HeapAlloc); grown > 16<<20 {
		t.Errorf("heap grew by %d MiB during a 60 MiB upload, want under 16 MiB", grown>>20)
	}
}

func TestObjstore_AC5_s3SmallObjectIsOneRequest(t *testing.T) {
	fake := newFakeS3(t, "ev", false)
	s := testS3(t, fake, 0)
	put(t, s, "k/small.json", `{"a":1}`)
	if fake.puts != 1 || fake.parts != 0 {
		t.Errorf("a 7 byte object took %d puts and %d parts", fake.puts, fake.parts)
	}
	body, info := readAll(t, s, "k/small.json")
	if string(body) != `{"a":1}` || info.ContentType != "application/json" || info.Size != 7 {
		t.Errorf("read back %q %+v", body, info)
	}
}

func TestObjstore_AC5_listPaginationIsOrderedAndCursorsResume(t *testing.T) {
	keys := []string{"l/a", "l/b", "l/c", "l/d", "l/e", "m/x"}
	want := keys[:5]
	mk := map[string]func(t *testing.T) Store{
		"fs":  func(t *testing.T) Store { return testFS(t, func(c *FSConfig) { c.PageSize = 2 }) },
		"s3":  func(t *testing.T) Store { return testS3(t, newFakeS3(t, "ev", false), 2) },
		"gcs": func(t *testing.T) Store { return newGCS(newFakeGCS(), 2) },
	}
	for name, f := range mk {
		t.Run(name, func(t *testing.T) {
			s := f(t)
			for _, k := range []string{"l/c", "m/x", "l/a", "l/e", "l/b", "l/d"} {
				put(t, s, k, k)
			}
			wantKeys(t, s, "l/", 2, want)
			wantKeys(t, s, "none/", 2, nil)
			page, err := s.List(bg, "l/", "l/b")
			if err != nil || len(page.Items) != 2 || page.Items[0].Key != "l/c" || page.NextCursor == "" {
				t.Errorf("List after cursor l/b = %+v, %v", page, err)
			}
		})
	}
}

func TestObjstore_AC5_fsListOrdersByKeyNotByDirectory(t *testing.T) {
	s := testFS(t, func(c *FSConfig) { c.PageSize = 10 })
	for _, k := range []string{"a/b", "a-b", "a.b", "a0"} {
		put(t, s, k, "x")
	}
	got, _ := listAll(t, s, "a")
	if strings.Join(got, ",") != "a-b,a.b,a/b,a0" {
		t.Errorf("fs List order = %v, want byte order a-b,a.b,a/b,a0", got)
	}
}

func TestObjstore_AC5_fsWritesAreAtomicAndKeepMetadata(t *testing.T) {
	root := t.TempDir()
	s := testFS(t, func(c *FSConfig) { c.Root = root })
	info := put(t, s, "qa/t/p/T/pass1/junit.xml", "<x/>")
	if info.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte("<x/>"))) || info.ContentType != "application/xml" {
		t.Errorf("Put = %+v", info)
	}
	head, err := s.Head(bg, info.Key)
	if err != nil || head.SHA256 != info.SHA256 || head.Size != 4 || head.ContentType != "application/xml" {
		t.Errorf("Head = %+v, %v", head, err)
	}

	boom := errors.New("connection reset")
	_, err = s.Put(bg, "qa/t/p/T/pass1/half.bin", io.MultiReader(strings.NewReader("partial"), &failingReader{boom}), -1, "")
	if !errors.Is(err, boom) {
		t.Fatalf("Put with a failing reader = %v", err)
	}
	if _, err := s.Head(bg, "qa/t/p/T/pass1/half.bin"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a failed write left a visible object: %v", err)
	}
	if leftovers, _ := os.ReadDir(filepath.Join(root, fsTmpDir)); len(leftovers) != 0 {
		t.Errorf("temporary files left behind: %v", leftovers)
	}

	if _, err := s.Put(bg, info.Key, strings.NewReader("<y/>"), 4, ""); err != nil {
		t.Fatal(err)
	}
	if body, _ := readAll(t, s, info.Key); string(body) != "<y/>" {
		t.Errorf("an overwrite left %q", body)
	}

	if err := s.Delete(bg, info.Key); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, fsDataDir)); len(entries) != 0 {
		t.Errorf("Delete left empty directories in data: %v", entries)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, fsMetaDir)); len(entries) != 0 {
		t.Errorf("Delete left metadata behind: %v", entries)
	}
}

func TestObjstore_AC5_fsFailedMetadataWriteLeavesNoNewObject(t *testing.T) {
	root := t.TempDir()
	s := testFS(t, func(c *FSConfig) { c.Root = root })
	blockMeta := func(key string) {
		t.Helper()
		mp := s.metaPath(key)
		if err := os.RemoveAll(mp); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(mp, "block"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	noTmp := func() {
		t.Helper()
		if leftovers, _ := os.ReadDir(filepath.Join(root, fsTmpDir)); len(leftovers) != 0 {
			t.Errorf("temporary files left behind: %v", leftovers)
		}
	}

	fresh := "qa/t/p/T/pass1/new.xml"
	blockMeta(fresh)
	if _, err := s.Put(bg, fresh, strings.NewReader("<new/>"), 6, ""); err == nil {
		t.Fatal("Put succeeded although its metadata could not be written")
	}
	if _, err := s.Head(bg, fresh); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a failed Put left the new object in place: %v", err)
	}
	noTmp()

	old := put(t, s, "qa/t/p/T/pass1/old.xml", "<old/>")
	oldMeta, err := os.ReadFile(s.metaPath(old.Key))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.metaPath(old.Key)); err != nil {
		t.Fatal(err)
	}
	blockMeta(old.Key)
	if _, err := s.Put(bg, old.Key, strings.NewReader("<replaced/>"), 11, "text/plain"); err == nil {
		t.Fatal("overwrite succeeded although its metadata could not be written")
	}
	if body, _ := readAll(t, s, old.Key); string(body) != "<old/>" {
		t.Errorf("a failed overwrite left %q, want the previous bytes", body)
	}
	if err := os.RemoveAll(s.metaPath(old.Key)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.metaPath(old.Key), oldMeta, 0o600); err != nil {
		t.Fatal(err)
	}
	if head, err := s.Head(bg, old.Key); err != nil || head.SHA256 != old.SHA256 || head.Size != 6 {
		t.Errorf("Head after a failed overwrite = %+v, %v; want the previous object %+v", head, err, old)
	}
	noTmp()
}

type failingReader struct{ err error }

func (f *failingReader) Read([]byte) (int, error) { return 0, f.err }

func TestObjstore_AC5_fsPutStopsWhenTheContextEnds(t *testing.T) {
	s := testFS(t)
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := s.Put(ctx, "k/c", &patternReader{left: 1 << 20}, -1, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("Put on a canceled context = %v", err)
	}
	if _, err := s.Head(bg, "k/c"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("object exists after a canceled Put: %v", err)
	}
}

func TestObjstore_AC5_fsSignedURLTokenRoundTripExpiryAndTamper(t *testing.T) {
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	clock := &now
	s := testFS(t, func(c *FSConfig) {
		c.Now = func() time.Time { return *clock }
		c.BaseURL = "https://qa.example.test/"
	})
	put(t, s, "qa/t/p/T/pass1/a.txt", "hello")

	u, err := s.SignedURL(bg, "qa/t/p/T/pass1/a.txt", SignedURLTTL)
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "https://qa.example.test/v1/objects/"
	if !strings.HasPrefix(u, prefix) {
		t.Fatalf("SignedURL = %q, want prefix %s", u, prefix)
	}
	token := strings.TrimPrefix(u, prefix)
	rc, info, err := s.OpenSigned(bg, token)
	if err != nil {
		t.Fatalf("OpenSigned: %v", err)
	}
	b, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(b) != "hello" || info.Key != "qa/t/p/T/pass1/a.txt" || info.ContentType != "text/plain; charset=utf-8" {
		t.Errorf("OpenSigned = %q %+v", b, info)
	}

	payload, sig, _ := strings.Cut(token, ".")
	forged := map[string]string{
		"flipped signature": payload + "." + flip(sig),
		"flipped payload":   flip(payload) + "." + sig,
		"no signature":      payload,
		"empty":             "",
		"garbage":           "a.b",
	}
	for name, tok := range forged {
		if _, _, err := s.OpenSigned(bg, tok); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("%s: OpenSigned = %v, want ErrNotFound", name, err)
		}
	}
	other := testFS(t, func(c *FSConfig) {
		c.SignKey = []byte("another-key-0123456789")
		c.Now = func() time.Time { return *clock }
	})
	put(t, other, "qa/t/p/T/pass1/a.txt", "hello")
	if _, _, err := other.OpenSigned(bg, token); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a token signed with another key opened: %v", err)
	}

	*clock = now.Add(SignedURLTTL - time.Second)
	if _, _, err := s.OpenSigned(bg, token); err != nil {
		t.Errorf("token one second before expiry: %v", err)
	}
	*clock = now.Add(SignedURLTTL)
	if _, _, err := s.OpenSigned(bg, token); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("expired token: %v", err)
	}
	if _, err := s.SignedURL(bg, "k", 0); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("SignedURL with ttl 0 = %v", err)
	}
	unsigned := testFS(t, func(c *FSConfig) { c.SignKey = nil })
	if _, err := unsigned.SignedURL(bg, "k", time.Minute); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("SignedURL without a key = %v", err)
	}
	if !Streams(s) || Streams(testS3(t, newFakeS3(t, "ev", false), 0)) {
		t.Error("only the fs store streams its downloads")
	}
}

func flip(s string) string {
	if s == "" {
		return "x"
	}
	c := byte('A')
	if s[0] == 'A' {
		c = 'B'
	}
	return string(c) + s[1:]
}

func TestObjstore_AC5_s3SignedURLDownloadsWithoutCredentials(t *testing.T) {
	fake := newFakeS3(t, "ev", false)
	s := testS3(t, fake, 0)
	put(t, s, "qa/t1/p-hos/HOS-1/pass1/junit.xml", "<testsuite/>")
	u, err := s.SignedURL(bg, "qa/t1/p-hos/HOS-1/pass1/junit.xml", SignedURLTTL)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{fake.srv.URL + "/ev/qa/t1/p-hos/HOS-1/pass1/junit.xml?", "X-Amz-Signature=", "X-Amz-Expires=900"} {
		if !strings.Contains(u, want) {
			t.Errorf("signed URL %q lacks %q", u, want)
		}
	}
	req, _ := http.NewRequestWithContext(bg, http.MethodGet, u, http.NoBody)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "<testsuite/>" {
		t.Errorf("GET signed URL = %d %q", resp.StatusCode, body)
	}
}

func TestObjstore_AC5_s3MissingKeyAndDeleteSemantics(t *testing.T) {
	s := testS3(t, newFakeS3(t, "ev", false), 0)
	if _, _, err := s.Get(bg, "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Get = %v", err)
	}
	if _, err := s.Head(bg, "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Head = %v", err)
	}
	if err := s.Delete(bg, "nope"); err != nil {
		t.Errorf("Delete of a missing key = %v", err)
	}
}

func TestObjstore_AC5_s3ConfigValidation(t *testing.T) {
	if _, err := NewS3(bg, S3Config{Bucket: ""}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty bucket: %v", err)
	}
	if _, err := NewS3(bg, S3Config{Bucket: "b", AccessKey: "only"}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("half a key pair: %v", err)
	}
	if _, err := NewGCS(bg, GCSConfig{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("gcs empty bucket: %v", err)
	}
	if _, err := NewFS(FSConfig{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("fs empty root: %v", err)
	}
}

func TestObjstore_AC5_gcsStreamsAndSigns(t *testing.T) {
	b := newFakeGCS()
	s := newGCS(b, 0)
	info, err := s.Put(bg, "k/a.wav", strings.NewReader("RIFF"), 4, "")
	if err != nil || info.ContentType != "audio/wav" || info.Size != 4 {
		t.Fatalf("Put = %+v, %v", info, err)
	}
	u, err := s.SignedURL(bg, "k/a.wav", SignedURLTTL)
	if err != nil || !strings.Contains(u, "k/a.wav") || !strings.Contains(u, "ttl=900") {
		t.Errorf("SignedURL = %q, %v", u, err)
	}
	if err := s.Delete(bg, "k/a.wav"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(bg, "k/a.wav"); err != nil {
		t.Errorf("second Delete = %v", err)
	}
	if _, _, err := s.Get(bg, "k/a.wav"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Get after Delete = %v", err)
	}
	boom := errors.New("upload broke")
	if _, err := s.Put(bg, "k/b", &failingReader{boom}, -1, ""); !errors.Is(err, boom) {
		t.Errorf("Put with a failing reader = %v", err)
	}
	if _, err := s.Head(bg, "k/b"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a failed upload left an object: %v", err)
	}
}

func TestObjstore_AC5_readinessCheckIsAPutGetDeleteCanary(t *testing.T) {
	s := testFS(t)
	if err := Check(bg, s); err != nil {
		t.Fatalf("Check = %v", err)
	}
	if keys, _ := listAll(t, s, ""); len(keys) != 0 {
		t.Errorf("the canary left %v", keys)
	}

	for name, broken := range map[string]Store{
		"put":      brokenStore{Store: s, failPut: true},
		"get":      brokenStore{Store: s, failGet: true},
		"delete":   brokenStore{Store: s, failDelete: true},
		"mismatch": brokenStore{Store: s, corruptGet: true},
	} {
		if err := Check(bg, broken); err == nil {
			t.Errorf("Check passed with a failing %s", name)
		}
	}
}

type brokenStore struct {
	Store
	failPut, failGet, failDelete, corruptGet bool
}

func (b brokenStore) Put(ctx context.Context, key string, r io.Reader, size int64, ct string) (Object, error) {
	if b.failPut {
		return Object{}, errors.New("put refused")
	}
	return b.Store.Put(ctx, key, r, size, ct)
}

func (b brokenStore) Get(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	if b.failGet {
		return nil, Object{}, errors.New("get refused")
	}
	rc, info, err := b.Store.Get(ctx, key)
	if err == nil && b.corruptGet {
		_ = rc.Close()
		return io.NopCloser(bytes.NewReader([]byte("different"))), info, nil
	}
	return rc, info, err
}

func (b brokenStore) Delete(ctx context.Context, key string) error {
	if b.failDelete {
		return errors.New("delete refused")
	}
	return b.Store.Delete(ctx, key)
}

func TestObjstore_AC5_configFromEnvAndNew(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	c := ConfigFromEnv(env(nil))
	if c.Kind != KindS3 || c.Bucket != DefaultBucket || c.FSRoot != DefaultFSRoot || c.Endpoint != "" {
		t.Errorf("defaults = %+v", c)
	}
	c = ConfigFromEnv(env(map[string]string{
		EnvKind: " FS ", EnvEvidenceBkt: "legacy", EnvEndpoint: "http://minio:9000", EnvFSRoot: "/data",
		EnvAccessKeyRef: "store:minio-a", EnvSecretKeyRef: "store:minio-s",
	}))
	want := Config{Kind: "fs", Bucket: "legacy", Endpoint: "http://minio:9000", FSRoot: "/data", AccessKeyRef: "store:minio-a", SecretKeyRef: "store:minio-s"}
	if c != want {
		t.Errorf("config = %+v, want %+v", c, want)
	}
	if c := ConfigFromEnv(env(map[string]string{EnvBucket: "primary", EnvEvidenceBkt: "legacy"})); c.Bucket != "primary" {
		t.Errorf("QA_OBJSTORE_BUCKET must win over QA_EVIDENCE_BUCKET, got %q", c.Bucket)
	}

	store, err := New(bg, Config{Kind: KindFS, FSRoot: t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.(*FS); !ok {
		t.Fatalf("New(fs) = %T", store)
	}
	if u, err := store.SignedURL(bg, "k", time.Minute); err != nil || !strings.HasPrefix(u, SignedPath) {
		t.Errorf("an fs store without a key ref must sign with a random key: %q, %v", u, err)
	}
	s3store, err := New(bg, Config{Kind: KindS3, Bucket: "b", Endpoint: "http://localhost:9", AccessKeyRef: "store:a", SecretKeyRef: "store:s"}, staticSecrets{"store:a": "AK", "store:s": "SK"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s3store.(*S3); !ok {
		t.Fatalf("New(s3) = %T", s3store)
	}
	if _, err := New(bg, Config{Kind: KindS3, Bucket: "b", AccessKeyRef: "store:a", SecretKeyRef: "store:s"}, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("refs without a resolver: %v", err)
	}
	if _, err := New(bg, Config{Kind: KindS3, Bucket: "b", AccessKeyRef: "store:missing", SecretKeyRef: "store:s"}, staticSecrets{}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unresolvable ref: %v", err)
	}
	if _, err := New(bg, Config{Kind: "ftp"}, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown kind: %v", err)
	}
}

type staticSecrets map[string]string

func (s staticSecrets) Resolve(_ context.Context, ref string) (string, error) {
	if v, ok := s[ref]; ok {
		return v, nil
	}
	return "", fmt.Errorf("%w: %s", ports.ErrNotFound, ref)
}
