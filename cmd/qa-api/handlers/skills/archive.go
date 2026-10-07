package skills

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// MaxImportBytes is the largest skill folder an import accepts, as an upload
// and again once unpacked.
const MaxImportBytes = 20 << 20

var errArchive = errors.New("skills: unreadable archive")

// readZip unpacks a zip into relative path to content. It refuses a path that
// escapes the folder, skips directories, VCS metadata and macOS resource forks,
// and stops when the unpacked size passes limit, whatever the headers claim.
func readZip(data []byte, limit int64) (map[string][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: not a zip file", errArchive)
	}
	files := map[string][]byte{}
	var total int64
	for _, f := range zr.File {
		name := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if f.FileInfo().IsDir() || skipPath(name) {
			continue
		}
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return nil, fmt.Errorf("%w: entry escapes the folder", errArchive)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: entry cannot be read", errArchive)
		}
		body, err := io.ReadAll(io.LimitReader(rc, limit-total+1))
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: entry cannot be read", errArchive)
		}
		total += int64(len(body))
		if total > limit {
			return nil, errTooLarge
		}
		files[name] = body
	}
	return files, nil
}

var errTooLarge = errors.New("skills: skill folder is too large")

func skipPath(name string) bool {
	return strings.HasPrefix(name, "__MACOSX/") || name == ".git" || strings.HasPrefix(name, ".git/") || strings.Contains(name, "/.git/")
}

// unwrap strips the single top-level folder an archive usually carries, so
// both skill.yaml and <key>/skill.yaml work. It returns the folder name, or
// "" when skill.yaml sits at the root.
func unwrap(files map[string][]byte) (map[string][]byte, string) {
	if _, ok := files[skillYAMLFile]; ok {
		return files, ""
	}
	var root string
	for p := range files {
		top, _, nested := strings.Cut(p, "/")
		if !nested || (root != "" && top != root) {
			return files, ""
		}
		root = top
	}
	if _, ok := files[root+"/"+skillYAMLFile]; !ok {
		return files, ""
	}
	out := make(map[string][]byte, len(files))
	for p, b := range files {
		out[strings.TrimPrefix(p, root+"/")] = b
	}
	return out, root
}
