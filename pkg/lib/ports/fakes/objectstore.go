package fakes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type storedObject struct {
	data []byte
	info common.ObjectInfo
}

// ObjectStore is a map of key to bytes. List returns pageSize keys per page.
type ObjectStore struct {
	base
	objects  map[string]storedObject
	pageSize int
}

var _ ports.ObjectStore = (*ObjectStore)(nil)

// NewObjectStore returns an empty store with 100 keys per List page.
func NewObjectStore() *ObjectStore {
	return &ObjectStore{objects: map[string]storedObject{}, pageSize: 100}
}

// WithPageSize sets how many keys List returns per page.
func (f *ObjectStore) WithPageSize(n int) *ObjectStore {
	f.mu.Lock()
	defer f.mu.Unlock()
	if n > 0 {
		f.pageSize = n
	}
	return f
}

// Put implements ports.ObjectStore. A size that does not match the bytes read is ErrInvalid.
func (f *ObjectStore) Put(_ context.Context, key string, r io.Reader, size int64, contentType string) (common.ObjectInfo, error) {
	unlock, err := f.begin("Put", key)
	if err != nil {
		return common.ObjectInfo{}, err
	}
	defer unlock()
	if key == "" {
		return common.ObjectInfo{}, fmt.Errorf("%w: key is required", ports.ErrInvalid)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		return common.ObjectInfo{}, err
	}
	if size >= 0 && int64(buf.Len()) != size {
		return common.ObjectInfo{}, fmt.Errorf("%w: declared size %d, read %d", ports.ErrInvalid, size, buf.Len())
	}
	sum := sha256.Sum256(buf.Bytes())
	info := common.ObjectInfo{Key: key, Size: int64(buf.Len()), ContentType: contentType, SHA256: hex.EncodeToString(sum[:])}
	f.objects[key] = storedObject{data: buf.Bytes(), info: info}
	return info, nil
}

// Get implements ports.ObjectStore.
func (f *ObjectStore) Get(_ context.Context, key string) (io.ReadCloser, common.ObjectInfo, error) {
	unlock, err := f.begin("Get", key)
	if err != nil {
		return nil, common.ObjectInfo{}, err
	}
	defer unlock()
	o, ok := f.objects[key]
	if !ok {
		return nil, common.ObjectInfo{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	return io.NopCloser(bytes.NewReader(o.data)), o.info, nil
}

// Head implements ports.ObjectStore.
func (f *ObjectStore) Head(_ context.Context, key string) (common.ObjectInfo, error) {
	unlock, err := f.begin("Head", key)
	if err != nil {
		return common.ObjectInfo{}, err
	}
	defer unlock()
	o, ok := f.objects[key]
	if !ok {
		return common.ObjectInfo{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	return o.info, nil
}

// Delete implements ports.ObjectStore.
func (f *ObjectStore) Delete(_ context.Context, key string) error {
	unlock, err := f.begin("Delete", key)
	if err != nil {
		return err
	}
	defer unlock()
	delete(f.objects, key)
	return nil
}

// List implements ports.ObjectStore. The cursor is the last key of the previous page.
func (f *ObjectStore) List(_ context.Context, prefix, cursor string) (common.ObjectPage, error) {
	unlock, err := f.begin("List", prefix)
	if err != nil {
		return common.ObjectPage{}, err
	}
	defer unlock()
	keys := make([]string, 0, len(f.objects))
	for k := range f.objects {
		if strings.HasPrefix(k, prefix) && k > cursor {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	page := common.ObjectPage{Items: []common.ObjectInfo{}}
	for i, k := range keys {
		if i == f.pageSize {
			page.NextCursor = keys[i-1]
			break
		}
		page.Items = append(page.Items, f.objects[k].info)
	}
	return page, nil
}

// SignedURL implements ports.ObjectStore.
func (f *ObjectStore) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	unlock, err := f.begin("SignedURL", key)
	if err != nil {
		return "", err
	}
	defer unlock()
	if _, ok := f.objects[key]; !ok {
		return "", fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	return fmt.Sprintf("fake://signed/%s?ttl=%d", key, int64(ttl.Seconds())), nil
}
