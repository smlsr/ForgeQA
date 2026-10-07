package skills

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const (
	// MaxImportBytes is the size limit of an imported zip, compressed and unpacked.
	MaxImportBytes = 20 << 20
	maxImportFiles = 2000

	manifestFile = "skill.yaml"
	guideFile    = "SKILL.md"
)

var (
	errBadZip     = errors.New("the upload is not a valid zip archive")
	errTooLarge   = errors.New("the skill folder is larger than 20 MiB")
	errUnsafePath = errors.New("the archive holds a path outside the skill folder")
	errNoManifest = errors.New("the folder has no skill.yaml")
	refPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
)

// Folder is a skill folder: slash separated paths relative to its root and
// their bytes. Name is the directory name the folder had in the archive, empty
// when skill.yaml sat at the archive root.
type Folder struct {
	Name  string
	Files map[string][]byte
}

// Digest is the sha256 of the folder: every path and its bytes in path order.
func (f Folder) Digest() string {
	names := make([]string, 0, len(f.Files))
	for n := range f.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		fmt.Fprintf(h, "%d:%s\n%d:", len(n), n, len(f.Files[n]))
		h.Write(f.Files[n])
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// FolderFromFiles roots a set of archive paths at the shallowest skill.yaml.
// Names ending in "/", macOS resource forks and .DS_Store files are dropped.
func FolderFromFiles(files map[string][]byte) (Folder, error) {
	clean := make(map[string][]byte, len(files))
	for name, data := range files {
		p, ok := safePath(name)
		if !ok {
			return Folder{}, errUnsafePath
		}
		if p == "" || strings.HasPrefix(p, "__MACOSX/") || path.Base(p) == ".DS_Store" {
			continue
		}
		clean[p] = data
	}
	root, found := "", false
	for p := range clean {
		if path.Base(p) != manifestFile {
			continue
		}
		dir := path.Dir(p)
		if dir == "." {
			dir = ""
		}
		if !found || strings.Count(dir, "/") < strings.Count(root, "/") || (dir == "" && root != "") {
			root, found = dir, true
		}
	}
	if !found {
		return Folder{Files: clean}, nil
	}
	out := Folder{Files: map[string][]byte{}}
	if root != "" {
		out.Name = path.Base(root)
	}
	prefix := ""
	if root != "" {
		prefix = root + "/"
	}
	for p, data := range clean {
		if strings.HasPrefix(p, prefix) {
			out.Files[strings.TrimPrefix(p, prefix)] = data
		}
	}
	return out, nil
}

func safePath(name string) (string, bool) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasSuffix(name, "/") {
		return "", true
	}
	if strings.HasPrefix(name, "/") {
		return "", false
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return "", false
		}
	}
	return path.Clean(name), true
}

// ReadZip unpacks a zip into a Folder. It refuses archives whose unpacked size
// exceeds MaxImportBytes, that hold more than 2000 files, symlinks or paths
// that leave the folder.
func ReadZip(data []byte) (Folder, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Folder{}, errBadZip
	}
	if len(zr.File) > maxImportFiles {
		return Folder{}, errTooLarge
	}
	var total uint64
	files := map[string][]byte{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Mode()&fs.ModeSymlink != 0 {
			return Folder{}, errUnsafePath
		}
		total += f.UncompressedSize64
		if total > MaxImportBytes {
			return Folder{}, errTooLarge
		}
		rc, err := f.Open()
		if err != nil {
			return Folder{}, errBadZip
		}
		b, err := io.ReadAll(io.LimitReader(rc, MaxImportBytes+1))
		_ = rc.Close()
		if err != nil {
			return Folder{}, errBadZip
		}
		if len(b) > MaxImportBytes {
			return Folder{}, errTooLarge
		}
		files[f.Name] = b
	}
	return FolderFromFiles(files)
}

// Violation is one manifest problem reported by a 422.
type Violation struct {
	Pointer string `json:"pointer"`
	Message string `json:"message"`
}

// Validate parses skill.yaml and checks it against schemas/skill.json. It
// returns the manifest, or the violations with a JSON pointer each. The key
// must equal the folder name when the folder had one.
func Validate(f Folder) (common.SkillManifest, []Violation) {
	var m common.SkillManifest
	raw, ok := f.Files[manifestFile]
	if !ok {
		return m, []Violation{{Pointer: "", Message: errNoManifest.Error()}}
	}
	var doc any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return m, []Violation{{Pointer: "", Message: "skill.yaml is not valid YAML"}}
	}
	asJSON, err := json.Marshal(doc)
	if err != nil || len(asJSON) == 0 || asJSON[0] != '{' {
		return m, []Violation{{Pointer: "", Message: "skill.yaml must be a mapping with string keys"}}
	}
	if err := jsonschema.Validate("skill", asJSON); err != nil {
		var ve *jsonschema.ValidationError
		if errors.As(err, &ve) {
			return m, violationsOf(ve)
		}
		return m, []Violation{{Pointer: "", Message: "skill.yaml could not be validated"}}
	}
	if err := json.Unmarshal(asJSON, &m); err != nil {
		return m, []Violation{{Pointer: "", Message: "skill.yaml does not match the manifest shape"}}
	}
	if f.Name != "" && f.Name != m.Key {
		return m, []Violation{{Pointer: "/key", Message: "key must equal the folder name " + f.Name}}
	}
	return m, nil
}

var (
	missingProps = regexp.MustCompile(`^missing propert(?:y|ies) (.+)$`)
	quotedName   = regexp.MustCompile(`'([^']+)'`)
	pointerEsc   = strings.NewReplacer("~", "~0", "/", "~1")
)

// violationsOf turns the schema errors into one Violation per problem. A
// "missing properties 'a', 'b'" error sits at the parent object in the
// validator, so it is split into /parent/a and /parent/b, the place the author
// has to add the key.
func violationsOf(ve *jsonschema.ValidationError) []Violation {
	var out []Violation
	for _, v := range ve.Violations {
		match := missingProps.FindStringSubmatch(v.Message)
		if match == nil {
			out = append(out, Violation{Pointer: v.Pointer, Message: v.Message})
			continue
		}
		for _, name := range quotedName.FindAllStringSubmatch(match[1], -1) {
			out = append(out, Violation{Pointer: v.Pointer + "/" + pointerEsc.Replace(name[1]), Message: "is required"})
		}
	}
	return out
}

// checkGitURL accepts an https or ssh URL without credentials and a ref that is
// a plain branch, tag or commit name.
func checkGitURL(raw, ref string) (host string, err error) {
	u, perr := url.Parse(raw)
	if perr != nil || (u.Scheme != "https" && u.Scheme != "ssh") || u.Hostname() == "" || u.User != nil && u.Scheme == "https" {
		return "", errors.New("gitUrl must be an https or ssh URL without credentials")
	}
	if ref != "" && (!refPattern.MatchString(ref) || strings.Contains(ref, "..")) {
		return "", errors.New("ref must be a branch, tag or commit name")
	}
	return u.Hostname(), nil
}
