package objstore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakeS3 is an in-memory S3 API: single and multipart PUT, GET, HEAD, DELETE
// and ListObjectsV2 with continuation tokens, path-style. It does not check
// signatures; it records the requests it served.
type fakeS3 struct {
	t      *testing.T
	bucket string
	// discard keeps only the size and digest of each object, for the memory test.
	discard bool

	mu      sync.Mutex
	objects map[string]*fakeObject
	uploads map[string]*fakeUpload
	nextID  int
	puts    int
	parts   int
	srv     *httptest.Server
}

type fakeObject struct {
	data        []byte
	size        int64
	sha         string
	contentType string
}

type fakeUpload struct {
	key         string
	contentType string
	parts       map[int][]byte
	size        int64
	h           hash.Hash
}

func newFakeS3(t *testing.T, bucket string, discard bool) *fakeS3 {
	t.Helper()
	f := &fakeS3{t: t, bucket: bucket, discard: discard, objects: map[string]*fakeObject{}, uploads: map[string]*fakeUpload{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeS3) object(key string) (*fakeObject, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objects[key]
	return o, ok
}

func (f *fakeS3) xml(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(v)
}

func (f *fakeS3) noSuchKey(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f.xml(w, http.StatusNotFound, struct {
		XMLName xml.Name `xml:"Error"`
		Code    string
		Message string
	}{Code: "NoSuchKey", Message: "The specified key does not exist."})
}

func (f *fakeS3) serve(w http.ResponseWriter, r *http.Request) {
	rest, ok := strings.CutPrefix(r.URL.Path, "/"+f.bucket)
	if !ok {
		http.Error(w, "NoSuchBucket", http.StatusNotFound)
		return
	}
	key := strings.TrimPrefix(rest, "/")
	q := r.URL.Query()
	switch {
	case key == "" && r.Method == http.MethodGet:
		f.list(w, q)
	case r.Method == http.MethodPost && q.Has("uploads"):
		f.initiate(w, key, r)
	case r.Method == http.MethodPut && q.Has("partNumber"):
		f.uploadPart(w, r, q.Get("uploadId"), q.Get("partNumber"))
	case r.Method == http.MethodPost && q.Has("uploadId"):
		f.complete(w, r, q.Get("uploadId"))
	case r.Method == http.MethodDelete && q.Has("uploadId"):
		f.mu.Lock()
		delete(f.uploads, q.Get("uploadId"))
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPut:
		f.put(w, r, key)
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		f.get(w, r, key)
	case r.Method == http.MethodDelete:
		f.mu.Lock()
		delete(f.objects, key)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "unsupported "+r.Method+" "+r.URL.String(), http.StatusNotImplemented)
	}
}

func (f *fakeS3) store(key, contentType string, data []byte, size int64, sha string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := &fakeObject{size: size, sha: sha, contentType: contentType}
	if !f.discard {
		o.data = data
	}
	f.objects[key] = o
}

func (f *fakeS3) put(w http.ResponseWriter, r *http.Request, key string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sum := sha256.Sum256(body)
	f.mu.Lock()
	f.puts++
	f.mu.Unlock()
	f.store(key, r.Header.Get("Content-Type"), body, int64(len(body)), hex.EncodeToString(sum[:]))
	w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:8])+`"`)
	w.WriteHeader(http.StatusOK)
}

func (f *fakeS3) initiate(w http.ResponseWriter, key string, r *http.Request) {
	f.mu.Lock()
	f.nextID++
	id := "upload-" + strconv.Itoa(f.nextID)
	f.uploads[id] = &fakeUpload{key: key, contentType: r.Header.Get("Content-Type"), parts: map[int][]byte{}, h: sha256.New()}
	f.mu.Unlock()
	f.xml(w, http.StatusOK, struct {
		XMLName  xml.Name `xml:"InitiateMultipartUploadResult"`
		Bucket   string
		Key      string
		UploadId string
	}{Bucket: f.bucket, Key: key, UploadId: id})
}

func (f *fakeS3) uploadPart(w http.ResponseWriter, r *http.Request, id, number string) {
	n, _ := strconv.Atoi(number)
	f.mu.Lock()
	u := f.uploads[id]
	f.parts++
	f.mu.Unlock()
	if u == nil {
		http.Error(w, "NoSuchUpload", http.StatusNotFound)
		return
	}
	if f.discard {
		cp, err := io.Copy(io.MultiWriter(u.h), r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		u.size += cp
		f.mu.Unlock()
	} else {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		u.parts[n] = body
		f.mu.Unlock()
	}
	w.Header().Set("ETag", fmt.Sprintf(`"part-%d"`, n))
	w.WriteHeader(http.StatusOK)
}

func (f *fakeS3) complete(w http.ResponseWriter, r *http.Request, id string) {
	_, _ = io.Copy(io.Discard, r.Body)
	f.mu.Lock()
	u := f.uploads[id]
	delete(f.uploads, id)
	f.mu.Unlock()
	if u == nil {
		http.Error(w, "NoSuchUpload", http.StatusNotFound)
		return
	}
	if f.discard {
		f.store(u.key, u.contentType, nil, u.size, hex.EncodeToString(u.h.Sum(nil)))
	} else {
		nums := make([]int, 0, len(u.parts))
		for n := range u.parts {
			nums = append(nums, n)
		}
		sort.Ints(nums)
		var all []byte
		for _, n := range nums {
			all = append(all, u.parts[n]...)
		}
		sum := sha256.Sum256(all)
		f.store(u.key, u.contentType, all, int64(len(all)), hex.EncodeToString(sum[:]))
	}
	f.xml(w, http.StatusOK, struct {
		XMLName xml.Name `xml:"CompleteMultipartUploadResult"`
		Bucket  string
		Key     string
		ETag    string
	}{Bucket: f.bucket, Key: u.key, ETag: `"multipart"`})
}

func (f *fakeS3) get(w http.ResponseWriter, r *http.Request, key string) {
	o, ok := f.object(key)
	if !ok {
		f.noSuchKey(w, r)
		return
	}
	w.Header().Set("Content-Type", o.contentType)
	w.Header().Set("Content-Length", strconv.FormatInt(o.size, 10))
	w.Header().Set("ETag", `"x"`)
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(o.data)
	}
}

func (f *fakeS3) list(w http.ResponseWriter, q map[string][]string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	prefix, token := get("prefix"), get("continuation-token")
	max, _ := strconv.Atoi(get("max-keys"))
	if max <= 0 {
		max = 1000
	}
	f.mu.Lock()
	keys := make([]string, 0, len(f.objects))
	for k := range f.objects {
		if strings.HasPrefix(k, prefix) && k > token {
			keys = append(keys, k)
		}
	}
	sizes := map[string]int64{}
	for _, k := range keys {
		sizes[k] = f.objects[k].size
	}
	f.mu.Unlock()
	sort.Strings(keys)

	type content struct {
		Key  string
		Size int64
	}
	out := struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		Name                  string
		Prefix                string
		KeyCount              int
		MaxKeys               int
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
		Contents              []content
	}{Name: f.bucket, Prefix: prefix, MaxKeys: max}
	for i, k := range keys {
		if i == max {
			out.IsTruncated = true
			out.NextContinuationToken = keys[i-1]
			break
		}
		out.Contents = append(out.Contents, content{Key: k, Size: sizes[k]})
	}
	out.KeyCount = len(out.Contents)
	f.xml(w, http.StatusOK, out)
}
