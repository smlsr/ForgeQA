package fsx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const recursiveSuffix = "/**"

// RealPath returns the absolute path of p with every symlink resolved. The
// path need not exist: the deepest existing ancestor is resolved and the
// missing tail is appended, so a file about to be created gets the real
// location of its parent directory.
func RealPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("fsx: abs %q: %w", p, err)
	}
	existing, tail := abs, ""
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		if err == nil {
			return filepath.Join(resolved, tail), nil
		}
		parent := filepath.Dir(existing)
		if !errors.Is(err, fs.ErrNotExist) || parent == existing {
			return "", fmt.Errorf("fsx: resolve %q: %w", p, err)
		}
		tail = filepath.Join(filepath.Base(existing), tail)
		existing = parent
	}
}

// within reports whether target is root or lies below it. Both must be real
// absolute paths.
func within(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// WithinAny reports whether the real path of p lies inside at least one
// allowlist entry. Relative paths and entries resolve against the working
// directory. An entry is one of:
//
//   - a directory or file path: matches itself and everything below it;
//   - dir/**: matches dir and everything below it;
//   - a glob (filepath.Match syntax, no **): matches each existing path it
//     expands to and everything below it.
//
// Symlinks are resolved on both sides, so a link that leaves the allowlist is
// rejected even when its own name matches. Any error returns false.
func WithinAny(p string, allowlist []string) bool {
	target, err := RealPath(p)
	if err != nil {
		return false
	}
	for _, entry := range allowlist {
		for _, root := range expandEntry(entry) {
			if within(root, target) {
				return true
			}
		}
	}
	return false
}

func expandEntry(entry string) []string {
	entry = filepath.ToSlash(entry)
	if base, ok := strings.CutSuffix(entry, recursiveSuffix); ok {
		entry = base
		if entry == "" {
			entry = "/"
		}
	}
	if strings.Contains(entry, "**") {
		return nil
	}
	if !strings.ContainsAny(entry, "*?[") {
		root, err := RealPath(entry)
		if err != nil {
			return nil
		}
		return []string{root}
	}
	matches, err := filepath.Glob(filepath.FromSlash(entry))
	if err != nil {
		return nil
	}
	roots := make([]string, 0, len(matches))
	for _, m := range matches {
		if root, err := RealPath(m); err == nil {
			roots = append(roots, root)
		}
	}
	return roots
}

// CopyTree copies the directory tree at src to dst, creating dst. File modes
// are kept. It refuses symlinks and other non-regular files, an existing dst
// that is not a directory, and a dst inside src.
func CopyTree(src, dst string) error {
	realSrc, err := RealPath(src)
	if err != nil {
		return err
	}
	info, err := os.Stat(realSrc)
	if err != nil {
		return fmt.Errorf("fsx: stat %q: %w", src, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("fsx: copy source %q is not a directory", src)
	}
	realDst, err := RealPath(dst)
	if err != nil {
		return err
	}
	if within(realSrc, realDst) {
		return fmt.Errorf("fsx: destination %q is inside source %q", dst, src)
	}
	return filepath.WalkDir(realSrc, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		target := filepath.Join(realDst, strings.TrimPrefix(path, realSrc))
		fi, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, fi.Mode().Perm()|0o700)
		case fi.Mode().IsRegular():
			return copyFile(path, target, fi.Mode().Perm())
		default:
			return fmt.Errorf("fsx: refusing to copy %q (%s)", path, fi.Mode().Type())
		}
	})
}

func copyFile(src, dst string, perm fs.FileMode) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
	}()
	_, err = io.Copy(out, in)
	return err
}

// Sha256File returns the lower-case hex SHA-256 of the file at path.
func Sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("fsx: open %q: %w", path, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("fsx: hash %q: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// AtomicWrite writes data to path so that readers see either the old content
// or the new content, never a partial file. It writes a temporary file in the
// same directory, syncs it, sets perm and renames it over path.
func AtomicWrite(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("fsx: create temp in %q: %w", dir, err)
	}
	name := tmp.Name()
	err = fill(tmp, data, perm)
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("fsx: atomic write %q: %w", path, err)
	}
	return nil
}

// fill writes data to f, syncs it, sets its mode and closes it. The close
// error is reported even when an earlier step failed.
func fill(f *os.File, data []byte, perm fs.FileMode) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = f.Chmod(perm)
	}
	return errors.Join(err, f.Close())
}
