package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Origins of a catalog row.
const (
	OriginBundled  = "bundled"
	OriginImported = "imported"
	OriginLearned  = "learned"
)

// FileSkillYAML and FileSkillMD are the two files every skill folder has.
const (
	FileSkillYAML = "skill.yaml"
	FileSkillMD   = "SKILL.md"
)

// Skill is one loaded skill folder.
type Skill struct {
	// Manifest is skill.yaml, with the maturity the catalog holds.
	Manifest common.SkillManifest
	// Dir is the folder on disk.
	Dir string
	// Digest is sha256:<hex> over the folder at load or install time.
	Digest string
	// Origin is bundled, imported or learned.
	Origin string
	// ProjectID is empty for the platform catalog and the owning project otherwise.
	ProjectID string
}

// Key returns the skill key.
func (s *Skill) Key() string { return s.Manifest.Key }

var skippedDirs = map[string]bool{".git": true, "node_modules": true, "__pycache__": true}

// DigestDir returns sha256:<hex> over every regular file under dir: the
// slash-separated relative path and the content of each, in path order. File
// modes, timestamps, VCS metadata and dependency caches do not count.
func DigestDir(dir string) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != dir && skippedDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && d.Name() != ".DS_Store" {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, p := range files {
		rel, _ := filepath.Rel(dir, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(b)
		h.Write([]byte(strings.ReplaceAll(rel, string(filepath.Separator), "/")))
		h.Write([]byte{0})
		h.Write(sum[:])
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
