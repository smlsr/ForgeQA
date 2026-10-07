package s08author

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// SkillSource reads the files of a skill that ports.Skills does not carry.
type SkillSource interface {
	// Files returns the skill's SKILL.md and its templates and examples, keyed
	// by path relative to the skill folder.
	Files(ctx context.Context, key string) (skillMD string, files map[string]string, err error)
}

// maxSkillFile bounds one skill file: the bundle goes into a prompt.
const maxSkillFile = 256 << 10

// FSSkills reads skills from a file system laid out as <key>/SKILL.md,
// <key>/templates/** and <key>/examples/**. In production it is the skills/
// folder baked into the worker image.
type FSSkills struct{ FS fs.FS }

// Files implements SkillSource.
func (s FSSkills) Files(_ context.Context, key string) (string, map[string]string, error) {
	if key == "" || strings.ContainsAny(key, "/\\") || key == "." || key == ".." {
		return "", nil, fmt.Errorf("s08author: invalid skill key %q", key)
	}
	md, err := fs.ReadFile(s.FS, path.Join(key, "SKILL.md"))
	if err != nil {
		return "", nil, fmt.Errorf("s08author: skill %s: %w", key, err)
	}
	files := map[string]string{}
	for _, dir := range []string{"templates", "examples"} {
		root := path.Join(key, dir)
		err := fs.WalkDir(s.FS, root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			b, err := fs.ReadFile(s.FS, p)
			if err != nil {
				return err
			}
			if len(b) > maxSkillFile {
				return fmt.Errorf("s08author: skill file %s is larger than %d bytes", p, maxSkillFile)
			}
			files[strings.TrimPrefix(p, key+"/")] = string(b)
			return nil
		})
		if err != nil && !isNotExist(err) {
			return "", nil, err
		}
	}
	return string(md), files, nil
}

func isNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }
