package skills_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/skills"
)

func zipOf(t *testing.T, build func(zw *zip.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	build(zw)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSkills_Folder_RootsAtTheShallowestManifestAndDigestsStably(t *testing.T) {
	data := zipOf(t, func(zw *zip.Writer) {
		for _, n := range []string{"pack/redis-inject/skill.yaml", "pack/redis-inject/SKILL.md", "pack/redis-inject/templates/a.tmpl", "pack/README.md", "__MACOSX/pack/._x", "pack/.DS_Store"} {
			f, _ := zw.Create(n)
			_, _ = f.Write([]byte("content of " + n))
		}
		f, _ := zw.Create("pack/redis-inject/examples/nested/skill.yaml")
		_, _ = f.Write([]byte("deeper"))
	})
	f, err := skills.ReadZip(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "redis-inject" || len(f.Files) != 4 || f.Files["templates/a.tmpl"] == nil {
		t.Fatalf("folder = %q with %d files: %v", f.Name, len(f.Files), keys(f.Files))
	}
	again, _ := skills.ReadZip(data)
	if f.Digest() != again.Digest() || len(f.Digest()) != 64 {
		t.Errorf("digest is not stable: %s vs %s", f.Digest(), again.Digest())
	}
	again.Files["SKILL.md"] = []byte("changed")
	if f.Digest() == again.Digest() {
		t.Error("digest ignores file content")
	}
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestSkills_Folder_RefusesSymlinksAbsolutePathsAndTooManyFiles(t *testing.T) {
	link := zipOf(t, func(zw *zip.Writer) {
		h := &zip.FileHeader{Name: "skill.yaml"}
		h.SetMode(fs.ModeSymlink | 0o777)
		w, _ := zw.CreateHeader(h)
		_, _ = w.Write([]byte("/etc/passwd"))
	})
	if _, err := skills.ReadZip(link); err == nil {
		t.Error("a symlink entry was accepted")
	}
	abs := zipOf(t, func(zw *zip.Writer) { w, _ := zw.Create("/etc/skill.yaml"); _, _ = w.Write([]byte("x")) })
	if _, err := skills.ReadZip(abs); err == nil {
		t.Error("an absolute path was accepted")
	}
	many := zipOf(t, func(zw *zip.Writer) {
		for i := 0; i < 2001; i++ {
			w, _ := zw.Create(fmt.Sprintf("f%d.txt", i))
			_, _ = w.Write([]byte("x"))
		}
	})
	if _, err := skills.ReadZip(many); err == nil {
		t.Error("2001 files were accepted")
	}
	bomb := zipOf(t, func(zw *zip.Writer) {
		w, _ := zw.Create("big.bin")
		_, _ = w.Write(bytes.Repeat([]byte{0}, skills.MaxImportBytes+1))
	})
	if len(bomb) > skills.MaxImportBytes {
		t.Fatalf("the test archive is %d bytes compressed, it must be small", len(bomb))
	}
	if _, err := skills.ReadZip(bomb); err == nil {
		t.Error("a 20 MiB+ unpacked archive was accepted although it is small compressed")
	}
}

func TestSkills_Validate_ReportsEveryProblemWithAPointer(t *testing.T) {
	f := skills.Folder{Files: map[string][]byte{"skill.yaml": []byte("key: Bad_Key\nversion: 1.0.0\nexecution:\n  image: x\n")}}
	_, vs := skills.Validate(f)
	var got []string
	for _, v := range vs {
		got = append(got, v.Pointer)
	}
	for _, want := range []string{"/key", "/title", "/proves", "/applicability", "/execution/runner", "/maturity"} {
		if !contains(got, want) {
			t.Errorf("no violation at %s: %v", want, got)
		}
	}
	if _, vs := skills.Validate(skills.Folder{Files: map[string][]byte{"skill.yaml": []byte("- a\n- b\n")}}); len(vs) != 1 {
		t.Errorf("a YAML list = %v", vs)
	}
	if _, vs := skills.Validate(skills.Folder{Files: map[string][]byte{"skill.yaml": []byte("key: [unclosed")}}); len(vs) != 1 || !strings.Contains(vs[0].Message, "YAML") {
		t.Errorf("broken YAML = %v", vs)
	}
	if m, vs := skills.Validate(skills.Folder{Files: map[string][]byte{"skill.yaml": []byte(validSkillYAML)}}); len(vs) != 0 || m.Key != "redis-inject" {
		t.Errorf("valid manifest = %+v, %v", m, vs)
	}
}
