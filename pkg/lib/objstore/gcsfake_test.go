package objstore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/storage"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// fakeGCS is an in-memory gcsBucket. Page tokens are the last key of the page.
type fakeGCS struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
}

func newFakeGCS() *fakeGCS {
	return &fakeGCS{objects: map[string][]byte{}, types: map[string]string{}}
}

func (f *fakeGCS) write(_ context.Context, key, contentType string, r io.Reader) error {
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[key] = buf.Bytes()
	f.types[key] = contentType
	return nil
}

func (f *fakeGCS) read(_ context.Context, key string) (io.ReadCloser, Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.objects[key]
	if !ok {
		return nil, Object{}, storage.ErrObjectNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), Object{Key: key, Size: int64(len(b)), ContentType: f.types[key]}, nil
}

func (f *fakeGCS) attrs(_ context.Context, key string) (Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.objects[key]
	if !ok {
		return Object{}, storage.ErrObjectNotExist
	}
	return Object{Key: key, Size: int64(len(b)), ContentType: f.types[key]}, nil
}

func (f *fakeGCS) remove(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.objects[key]; !ok {
		return storage.ErrObjectNotExist
	}
	delete(f.objects, key)
	delete(f.types, key)
	return nil
}

func (f *fakeGCS) list(_ context.Context, prefix, cursor string, n int) (common.ObjectPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := make([]string, 0, len(f.objects))
	for k := range f.objects {
		if strings.HasPrefix(k, prefix) && k > cursor {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	page := common.ObjectPage{Items: []Object{}}
	for i, k := range keys {
		if i == n {
			page.NextCursor = keys[i-1]
			break
		}
		page.Items = append(page.Items, Object{Key: k, Size: int64(len(f.objects[k])), ContentType: f.types[k]})
	}
	return page, nil
}

func (f *fakeGCS) sign(key string, ttl time.Duration) (string, error) {
	return fmt.Sprintf("https://storage.example.test/%s?ttl=%s", key, strconv.Itoa(int(ttl.Seconds()))), nil
}
