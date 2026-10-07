package scout

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ScmReader is the read half of ports.Scm; any ports.Scm satisfies it.
type ScmReader interface {
	ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error)
	GetFile(ctx context.Context, ref, path string) ([]byte, error)
}

// ScmFS adapts a connector to a read-only fs.FS at one ref, so a hosted
// repository can be scanned without a clone. Each directory listing and each file
// read is one connector call.
func ScmFS(ctx context.Context, scm ScmReader, ref string) fs.FS {
	return &scmFS{ctx: ctx, scm: scm, ref: ref}
}

type scmFS struct {
	ctx context.Context
	scm ScmReader
	ref string
}

func (s *scmFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return &scmDir{info: scmInfo{name: ".", dir: true}}, nil
	}
	data, err := s.scm.GetFile(s.ctx, s.ref, name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return &scmFile{Reader: bytes.NewReader(data), info: scmInfo{name: path.Base(name), size: int64(len(data))}}, nil
}

func (s *scmFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	dir := name
	if dir == "." {
		dir = ""
	}
	files, err := s.scm.ListFiles(s.ctx, s.ref, dir)
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}
	out := make([]fs.DirEntry, 0, len(files))
	for _, f := range files {
		out = append(out, scmEntry{scmInfo{name: path.Base(strings.TrimSuffix(f.Path, "/")), size: f.Size, dir: f.IsDir}})
	}
	return out, nil
}

type scmInfo struct {
	name string
	size int64
	dir  bool
}

func (i scmInfo) Name() string { return i.name }
func (i scmInfo) Size() int64  { return i.size }
func (i scmInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (i scmInfo) ModTime() time.Time { return time.Time{} }
func (i scmInfo) IsDir() bool        { return i.dir }
func (i scmInfo) Sys() any           { return nil }

type scmEntry struct{ scmInfo }

func (e scmEntry) Type() fs.FileMode          { return e.Mode().Type() }
func (e scmEntry) Info() (fs.FileInfo, error) { return e.scmInfo, nil }

type scmFile struct {
	*bytes.Reader
	info scmInfo
}

func (f *scmFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *scmFile) Close() error               { return nil }

type scmDir struct{ info scmInfo }

func (d *scmDir) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *scmDir) Read([]byte) (int, error)   { return 0, io.EOF }
func (d *scmDir) Close() error               { return nil }
