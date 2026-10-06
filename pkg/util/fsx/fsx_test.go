package fsx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func TestFsx_AC3_SymlinkEscapeIsRejected(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "src", "main.go"), "package main")
	write(t, filepath.Join(root, "tests", "real.go"), "package tests")
	symlink(t, filepath.Join("..", "src", "main.go"), filepath.Join(root, "tests", "link.go"))
	chdir(t, root)

	if WithinAny("tests/link.go", []string{"tests/**"}) {
		t.Fatal("symlink pointing at src/main.go must not be within tests/**")
	}
	if !WithinAny("tests/real.go", []string{"tests/**"}) {
		t.Fatal("regular file inside tests/ must be within tests/**")
	}
}

func TestFsx_WithinAny_DirectoryLinkEscapeAndNewFiles(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "secret", "key.txt"), "k")
	write(t, filepath.Join(root, "work", "a.txt"), "a")
	symlink(t, filepath.Join("..", "secret"), filepath.Join(root, "work", "out"))
	chdir(t, root)

	if WithinAny("work/out/key.txt", []string{"work/**"}) {
		t.Fatal("file reached through an escaping directory link must be rejected")
	}
	if WithinAny("work/out/new.txt", []string{"work"}) {
		t.Fatal("not-yet-existing file below an escaping link must be rejected")
	}
	if !WithinAny("work/new/deeper/file.txt", []string{"work/**"}) {
		t.Fatal("not-yet-existing file below the allowlist must be allowed")
	}
	if WithinAny("work/../secret/key.txt", []string{"work/**"}) {
		t.Fatal("dot-dot escape must be rejected")
	}
}

func TestFsx_WithinAny_EntryForms(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "docs", "a.md"), "a")
	write(t, filepath.Join(root, "docs", "sub", "b.md"), "b")
	write(t, filepath.Join(root, "docsx", "c.md"), "c")
	write(t, filepath.Join(root, "top.txt"), "t")
	chdir(t, root)
	abs := func(p string) string { return filepath.Join(root, p) }

	cases := []struct {
		name  string
		path  string
		allow []string
		want  bool
	}{
		{"empty allowlist", "docs/a.md", nil, false},
		{"directory entry", "docs/sub/b.md", []string{"docs"}, true},
		{"directory itself", "docs", []string{"docs/**"}, true},
		{"sibling with shared prefix", "docsx/c.md", []string{"docs"}, false},
		{"exact file", "top.txt", []string{"top.txt"}, true},
		{"glob entry", "docs/sub/b.md", []string{"doc*"}, true},
		{"glob no match", "top.txt", []string{"nothing*"}, false},
		{"absolute path and entry", abs("docs/a.md"), []string{abs("docs") + "/**"}, true},
		{"double star in the middle unsupported", "docs/a.md", []string{"docs/**/a.md"}, false},
		{"bad glob", "docs/a.md", []string{"[unclosed"}, false},
		{"missing entry", "docs/a.md", []string{"no-such-dir/**"}, false},
		{"root entry", "top.txt", []string{"/**"}, true},
	}
	for _, c := range cases {
		if got := WithinAny(c.path, c.allow); got != c.want {
			t.Errorf("%s: WithinAny(%q, %v) = %v, want %v", c.name, c.path, c.allow, got, c.want)
		}
	}
}

func TestFsx_RealPath(t *testing.T) {
	root := t.TempDir()
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "dir", "f.txt"), "x")
	symlink(t, "dir", filepath.Join(root, "alias"))

	got, err := RealPath(filepath.Join(root, "alias", "f.txt"))
	if err != nil || got != filepath.Join(realRoot, "dir", "f.txt") {
		t.Fatalf("RealPath = %q, %v", got, err)
	}
	got, err = RealPath(filepath.Join(root, "alias", "new", "x.txt"))
	if err != nil || got != filepath.Join(realRoot, "dir", "new", "x.txt") {
		t.Fatalf("RealPath of missing tail = %q, %v", got, err)
	}
	chdir(t, root)
	got, err = RealPath("alias")
	if err != nil || got != filepath.Join(realRoot, "dir") {
		t.Fatalf("relative RealPath = %q, %v", got, err)
	}
}

func TestFsx_RealPath_ErrorsFailClosed(t *testing.T) {
	root := t.TempDir()
	symlink(t, "loop2", filepath.Join(root, "loop1"))
	symlink(t, "loop1", filepath.Join(root, "loop2"))
	if _, err := RealPath(filepath.Join(root, "loop1")); err == nil {
		t.Fatal("symlink loop must be an error")
	}
	if WithinAny(filepath.Join(root, "loop1"), []string{root}) {
		t.Fatal("unresolvable path must not be within anything")
	}
	if _, err := RealPath("bad\x00path"); err == nil {
		t.Fatal("invalid path must be an error")
	}
}

func TestFsx_CopyTree(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "a.txt"), "alpha")
	write(t, filepath.Join(src, "nested", "b.txt"), "beta")
	if err := os.Chmod(filepath.Join(src, "nested", "b.txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "out", "copy")
	if err := CopyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{"a.txt": "alpha", "nested/b.txt": "beta"} {
		b, err := os.ReadFile(filepath.Join(dst, rel))
		if err != nil || string(b) != want {
			t.Fatalf("%s = %q, %v", rel, b, err)
		}
	}
	fi, err := os.Stat(filepath.Join(dst, "nested", "b.txt"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode not preserved: %v %v", fi, err)
	}
	if err := CopyTree(src, dst); err != nil {
		t.Fatalf("copy over an existing tree: %v", err)
	}
}

func TestFsx_CopyTree_Refusals(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "a.txt"), "a")

	if err := CopyTree(src, filepath.Join(src, "inside")); err == nil || !strings.Contains(err.Error(), "inside source") {
		t.Fatalf("dst inside src: %v", err)
	}
	if err := CopyTree(filepath.Join(src, "a.txt"), filepath.Join(root, "x")); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("file source: %v", err)
	}
	if err := CopyTree(filepath.Join(root, "missing"), filepath.Join(root, "x")); err == nil {
		t.Fatal("missing source must fail")
	}
	if err := CopyTree("bad\x00", filepath.Join(root, "x")); err == nil {
		t.Fatal("bad source path must fail")
	}
	if err := CopyTree(src, "bad\x00"); err == nil {
		t.Fatal("bad destination path must fail")
	}

	symlink(t, "a.txt", filepath.Join(src, "link"))
	if err := CopyTree(src, filepath.Join(root, "withlink")); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("symlink in tree: %v", err)
	}
	if err := os.Remove(filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}

	blocked := filepath.Join(root, "blocked")
	write(t, blocked, "i am a file")
	if err := CopyTree(src, blocked); err == nil {
		t.Fatal("destination that is a file must fail")
	}
}

func TestFsx_CopyTree_UnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file modes")
	}
	root := t.TempDir()
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "a.txt"), "a")
	if err := os.Chmod(filepath.Join(src, "a.txt"), 0); err != nil {
		t.Fatal(err)
	}
	if err := CopyTree(src, filepath.Join(root, "out")); err == nil {
		t.Fatal("unreadable file must fail")
	}
	noList := filepath.Join(root, "nolist")
	write(t, filepath.Join(noList, "x"), "x")
	if err := os.Chmod(noList, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(noList, 0o755) })
	if err := CopyTree(noList, filepath.Join(root, "out2")); err == nil {
		t.Fatal("unlistable directory must fail")
	}
}

func TestFsx_Sha256File(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, "abc")
	got, err := Sha256File(p)
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if err != nil || got != want {
		t.Fatalf("Sha256File = %q, %v", got, err)
	}
	if _, err := Sha256File(filepath.Join(filepath.Dir(p), "missing")); err == nil {
		t.Fatal("missing file must fail")
	}
	if _, err := Sha256File(filepath.Dir(p)); err == nil {
		t.Fatal("directory must fail")
	}
}

func TestFsx_AtomicWrite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "out.json")
	if err := AtomicWrite(p, []byte("one"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(p, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "two" {
		t.Fatalf("content = %q, %v", b, err)
	}
	fi, err := os.Stat(p)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v", fi.Mode(), err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temp files left behind: %v %v", entries, err)
	}
}

func TestFsx_AtomicWrite_Failures(t *testing.T) {
	dir := t.TempDir()
	if err := AtomicWrite(filepath.Join(dir, "no", "such", "dir", "f"), []byte("x"), 0o600); err == nil {
		t.Fatal("missing directory must fail")
	}
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(target, "child"), "c")
	if err := AtomicWrite(target, []byte("x"), 0o600); err == nil {
		t.Fatal("renaming over a non-empty directory must fail")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("failed write must clean up its temp file: %v %v", entries, err)
	}
}

func TestFsx_RealPath_WorkingDirectoryGone(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	chdir(t, gone)
	if err := os.Remove(gone); err != nil {
		t.Skipf("cannot remove the working directory: %v", err)
	}
	if _, err := RealPath("relative.txt"); err == nil {
		t.Fatal("relative path without a working directory must fail")
	}
}

func TestFsx_WithinAny_UnresolvableEntryIsSkipped(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "ok", "f"), "f")
	symlink(t, "loop2", filepath.Join(root, "loop1"))
	symlink(t, "loop1", filepath.Join(root, "loop2"))
	allow := []string{filepath.Join(root, "loop1"), filepath.Join(root, "ok")}
	if !WithinAny(filepath.Join(root, "ok", "f"), allow) {
		t.Fatal("a broken entry must not hide a good one")
	}
	if WithinAny(filepath.Join(root, "other"), allow[:1]) {
		t.Fatal("a broken entry allows nothing")
	}
	if WithinAny(filepath.Join(root, "ok", "f"), []string{filepath.Join(root, "lo*")}) {
		t.Fatal("a glob expanding only to broken links allows nothing")
	}
}

func TestFsx_CopyTree_DestinationFileNotWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file modes")
	}
	root := t.TempDir()
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "a.txt"), "a")
	dst := filepath.Join(root, "dst")
	write(t, filepath.Join(dst, "a.txt"), "old")
	if err := os.Chmod(filepath.Join(dst, "a.txt"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := CopyTree(src, dst); err == nil {
		t.Fatal("read-only destination file must fail")
	}
}
