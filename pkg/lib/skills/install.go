package skills

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Limits on an imported skill.
const (
	maxZipFiles      = 2000
	maxZipFileBytes  = 16 << 20
	maxZipTotalBytes = 64 << 20
	gitTimeout       = 2 * time.Minute
)

var gitRefRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/+-]*$`)

// ImportSource is where an imported skill comes from: exactly one of Zip and GitURL.
type ImportSource struct {
	// Zip is an archive with skill.yaml at its root or inside one folder.
	Zip []byte
	// GitURL is an https repository whose root, or SubDir, holds the skill.
	GitURL string
	// Ref is the branch or tag to clone. Empty is the default branch.
	Ref string
	// SubDir is the folder of the repository that holds the skill.
	SubDir string
}

// InstallImported validates a skill from a zip or a git repository, writes it
// to <QA_SKILLS_IMPORTED_DIR>/<project>/<key>/ and records a qa_skills row
// owned by the project with origin imported and maturity proposed. It does not
// enable the skill: the project does that explicitly with Enable. A skill that
// fails validation is not written.
func (r *Registry) InstallImported(ctx context.Context, projectID string, src ImportSource) (*Skill, error) {
	return r.install(ctx, projectID, src, OriginImported, common.MaturityProposed)
}

// InstallExperimental installs the zip stored under zipKey in the object store
// as a skill the learning engine proposed: origin learned, maturity experimental.
func (r *Registry) InstallExperimental(ctx context.Context, projectID, zipKey string) (*Skill, error) {
	if r.opts.Objects == nil {
		return nil, invalid("no object store configured")
	}
	if zipKey == "" {
		return nil, invalid("a zip key is required")
	}
	rc, _, err := r.opts.Objects.Get(ctx, zipKey)
	if err != nil {
		return nil, fmt.Errorf("skills: read %s: %w", zipKey, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxZipTotalBytes+1))
	if err != nil {
		return nil, fmt.Errorf("skills: read %s: %w", zipKey, err)
	}
	if len(b) > maxZipTotalBytes {
		return nil, invalid("archive %s is larger than %d bytes", zipKey, maxZipTotalBytes)
	}
	return r.install(ctx, projectID, ImportSource{Zip: b}, OriginLearned, common.MaturityExperimental)
}

func (r *Registry) install(ctx context.Context, projectID string, src ImportSource, origin string, maturity common.Maturity) (*Skill, error) {
	if projectID == "" {
		return nil, invalid("a project id is required")
	}
	if (len(src.Zip) > 0) == (src.GitURL != "") {
		return nil, invalid("give exactly one of a zip and a git URL")
	}
	base := filepath.Join(r.importedPath(projectID, ""))
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, fmt.Errorf("skills: imported skills volume: %w", err)
	}
	stage, err := os.MkdirTemp(base, ".staging-")
	if err != nil {
		return nil, fmt.Errorf("skills: staging: %w", err)
	}
	defer os.RemoveAll(stage)

	if len(src.Zip) > 0 {
		err = extractZip(src.Zip, stage)
	} else {
		err = r.cloneGit(ctx, src, stage)
	}
	if err != nil {
		return nil, err
	}
	root, err := skillRoot(stage, src.SubDir)
	if err != nil {
		return nil, err
	}
	sk, errs := loadFolder(root, "")
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	key := sk.Key()
	if _, bundled := r.Get(key); bundled {
		return nil, fmt.Errorf("%w: skill key %s belongs to the platform catalog", ports.ErrConflict, key)
	}

	sk.Manifest.Maturity = maturity
	manifest, err := json.Marshal(sk.Manifest)
	if err != nil {
		return nil, fmt.Errorf("skills: install %s: %w", key, err)
	}
	dest := r.importedPath(projectID, key)
	rollback, commit, err := replaceDir(root, dest)
	if err != nil {
		return nil, fmt.Errorf("skills: install %s: %w", key, err)
	}
	sk.Dir, sk.Origin, sk.ProjectID = dest, origin, projectID
	row := CatalogRecord{Key: key, Version: sk.Manifest.Version, Maturity: string(maturity), Manifest: manifest, Digest: sk.Digest, Origin: origin, ProjectID: projectID}
	if err := r.store.PutProjectSkill(ctx, row); err != nil {
		rollback()
		return nil, err
	}
	commit()
	r.keepZip(ctx, projectID, sk, src.Zip)
	if err := r.changed(ctx, projectID, key, ActionImport); err != nil {
		return sk, err
	}
	r.log.Info().Str("skill_key", key).Str("project_id", projectID).Str("origin", origin).Msg("skill_installed")
	return sk, nil
}

// keepZip stores the archive in the object store so a lost volume can be
// rebuilt. A failure is logged: the volume copy is the one the runtime reads.
func (r *Registry) keepZip(ctx context.Context, projectID string, sk *Skill, zipBytes []byte) {
	if r.opts.Objects == nil {
		return
	}
	if len(zipBytes) == 0 {
		var err error
		if zipBytes, err = zipDir(sk.Dir); err != nil {
			r.log.Warn().Err(err).Str("skill_key", sk.Key()).Msg("skill_zip_failed")
			return
		}
	}
	key := fmt.Sprintf("skills-imported/%s/%s/%s.zip", projectID, sk.Key(), strings.TrimPrefix(sk.Digest, "sha256:"))
	if _, err := r.opts.Objects.Put(ctx, key, bytes.NewReader(zipBytes), int64(len(zipBytes)), "application/zip"); err != nil {
		r.log.Warn().Err(err).Str("skill_key", sk.Key()).Msg("skill_zip_not_stored")
	}
}

// replaceDir moves src to dest. An earlier install of the same skill is moved
// aside, not deleted: the returned rollback puts it back and commit drops it.
// If the move itself fails the earlier install is already back in place.
func replaceDir(src, dest string) (rollback func(), commit func(), err error) {
	noop := func() {}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return noop, noop, err
	}
	backup := ""
	if _, statErr := os.Lstat(dest); statErr == nil {
		b, err := os.MkdirTemp(filepath.Dir(dest), ".previous-")
		if err != nil {
			return noop, noop, err
		}
		backup = filepath.Join(b, "install")
		if err := os.Rename(dest, backup); err != nil {
			_ = os.RemoveAll(b)
			return noop, noop, err
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return noop, noop, statErr
	}
	restore := func() {
		_ = os.RemoveAll(dest)
		if backup != "" {
			_ = os.Rename(backup, dest)
			_ = os.RemoveAll(filepath.Dir(backup))
		}
	}
	if err := os.Rename(src, dest); err != nil {
		restore()
		return noop, noop, err
	}
	commit = func() {
		if backup != "" {
			_ = os.RemoveAll(filepath.Dir(backup))
		}
	}
	return restore, commit, nil
}

// skillRoot finds the folder holding skill.yaml: the stage itself, subDir, or
// the single folder the archive wraps everything in.
func skillRoot(stage, subDir string) (string, error) {
	if subDir != "" {
		c := path.Clean(subDir)
		if path.IsAbs(c) || c == ".." || strings.HasPrefix(c, "../") {
			return "", invalid("subDir %q must be inside the repository", subDir)
		}
		stage = filepath.Join(stage, filepath.FromSlash(c))
	}
	if _, err := os.Stat(filepath.Join(stage, FileSkillYAML)); err == nil {
		return stage, nil
	}
	entries, err := os.ReadDir(stage)
	if err == nil && len(entries) == 1 && entries[0].IsDir() {
		inner := filepath.Join(stage, entries[0].Name())
		if _, err := os.Stat(filepath.Join(inner, FileSkillYAML)); err == nil {
			return inner, nil
		}
	}
	return "", &ProblemError{Path: stage, Message: "no skill.yaml at the root of the import"}
}

// extractZip unpacks data into dir. It refuses entries that leave dir, links,
// too many files and archives that expand beyond the limits.
func extractZip(data []byte, dir string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return invalid("not a zip archive: %v", err)
	}
	if len(zr.File) > maxZipFiles {
		return invalid("archive has more than %d files", maxZipFiles)
	}
	var total int64
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		clean := path.Clean(name)
		if strings.ContainsRune(name, 0) || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
			return invalid("archive entry %q leaves the skill folder", f.Name)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return invalid("archive entry %q is a link", f.Name)
		}
		target := filepath.Join(dir, filepath.FromSlash(clean))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			return invalid("archive entry %q is not a regular file", f.Name)
		}
		if int64(f.UncompressedSize64) > maxZipFileBytes {
			return invalid("archive entry %q is larger than %d bytes", f.Name, maxZipFileBytes)
		}
		total += int64(f.UncompressedSize64)
		if total > maxZipTotalBytes {
			return invalid("archive expands beyond %d bytes", maxZipTotalBytes)
		}
		if err := writeZipFile(f, target); err != nil {
			return err
		}
	}
	return nil
}

func writeZipFile(f *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return invalid("archive entry %q: %v", f.Name, err)
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return invalid("archive entry %q: %v", f.Name, err)
	}
	n, err := io.Copy(out, io.LimitReader(rc, maxZipFileBytes+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxZipFileBytes {
		return invalid("archive entry %q is larger than %d bytes", f.Name, maxZipFileBytes)
	}
	return nil
}

func zipDir(dir string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (r *Registry) cloneGit(ctx context.Context, src ImportSource, dir string) error {
	raw := strings.TrimSpace(src.GitURL)
	u, err := url.Parse(raw)
	if err != nil || strings.HasPrefix(raw, "-") {
		return invalid("git URL %q is not valid", raw)
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "file" && r.opts.AllowFileGit:
	default:
		return invalid("git URL scheme %q is not allowed (https only)", u.Scheme)
	}
	if u.User != nil {
		if _, pw := u.User.Password(); pw {
			return invalid("git URL must not carry a password")
		}
	}
	args := []string{"clone", "--depth", "1", "--no-tags"}
	if src.Ref != "" {
		if !gitRefRe.MatchString(src.Ref) || strings.Contains(src.Ref, "..") {
			return invalid("git ref %q is not a branch or tag name", src.Ref)
		}
		args = append(args, "--branch", src.Ref)
	}
	args = append(args, "--", raw, dir)
	cctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=https:file", "GIT_CONFIG_NOSYSTEM=1"}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("skills: git clone: %w: %s", err, firstLine(strings.TrimSpace(string(out))))
	}
	return os.RemoveAll(filepath.Join(dir, ".git"))
}
