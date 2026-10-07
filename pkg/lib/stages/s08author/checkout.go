package s08author

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// errUnsafePath marks a changed path that would write outside the checkout,
// into .git, or through a symlink.
var errUnsafePath = errors.New("s08author: unsafe path")

type original struct {
	existed bool
	data    []byte
	mode    fs.FileMode
}

// checkout is the worker's own clone of the repository. Authored files are
// applied to it and remembered, so a violation can put every one back.
type checkout struct {
	dir       string
	base      string
	originals map[string]original
}

func newCheckout(dir, base string) *checkout {
	return &checkout{dir: dir, base: base, originals: map[string]original{}}
}

// resolve joins rel to the checkout after refusing anything that could leave it.
// No component of the path, existing or not yet created, may be a symlink.
func (c *checkout) resolve(rel string) (string, error) {
	clean := path.Clean(strings.ReplaceAll(rel, "\\", "/"))
	switch {
	case rel == "" || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../"):
		return "", fmt.Errorf("%w: %q leaves the repository", errUnsafePath, rel)
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".git" {
			return "", fmt.Errorf("%w: %q is inside .git", errUnsafePath, rel)
		}
	}
	cur := c.dir
	for _, part := range strings.Split(clean, "/") {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: %q goes through the symlink %s", errUnsafePath, rel, strings.TrimPrefix(cur, c.dir+string(filepath.Separator)))
		}
	}
	return filepath.Join(c.dir, filepath.FromSlash(clean)), nil
}

func (c *checkout) remember(rel, abs string) error {
	if _, ok := c.originals[rel]; ok {
		return nil
	}
	fi, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		c.originals[rel] = original{}
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: %q is not a regular file", errUnsafePath, rel)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	c.originals[rel] = original{existed: true, data: data, mode: fi.Mode().Perm()}
	return nil
}

func (c *checkout) write(rel string, data []byte) error {
	abs, err := c.resolve(rel)
	if err != nil {
		return err
	}
	if err := c.remember(rel, abs); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if o := c.originals[rel]; o.existed {
		mode = o.mode
	}
	return os.WriteFile(abs, data, mode)
}

func (c *checkout) remove(rel string) error {
	abs, err := c.resolve(rel)
	if err != nil {
		return err
	}
	if err := c.remember(rel, abs); err != nil {
		return err
	}
	if err := os.Remove(abs); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// apply puts the authored change into the checkout. content holds the new bytes
// of every added, modified or renamed-to file.
func (c *checkout) apply(files []common.ChangedFile, content map[string][]byte) error {
	for _, f := range files {
		if f.OldPath != "" || f.Status == "deleted" {
			old := f.OldPath
			if old == "" {
				old = f.Path
			}
			if err := c.remove(old); err != nil {
				return err
			}
		}
		if f.Status == "deleted" {
			continue
		}
		data, ok := content[f.Path]
		if !ok {
			return fmt.Errorf("s08author: no content collected for %s", f.Path)
		}
		if err := c.write(f.Path, data); err != nil {
			return err
		}
	}
	return nil
}

// revert restores the named paths to what the checkout held before apply.
func (c *checkout) revert(paths ...string) error {
	var errs []error
	for _, rel := range paths {
		o, ok := c.originals[rel]
		if !ok {
			continue
		}
		abs, err := c.resolve(rel)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !o.existed {
			if err := os.Remove(abs); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := os.WriteFile(abs, o.data, o.mode); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// revertAll restores every path apply touched.
func (c *checkout) revertAll() ([]string, error) {
	paths := make([]string, 0, len(c.originals))
	for p := range c.originals {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths, c.revert(paths...)
}
