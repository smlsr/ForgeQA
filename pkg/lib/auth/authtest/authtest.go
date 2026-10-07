// Package authtest builds the auth pieces tests need from the synthetic
// fixtures: the stub token table (tokens.json) and the seeded projects
// (seed-projects.json). It reads fixtures/data first and falls back to the
// identical frozen copies in FORGEQA/spec/fixtures, the same rule dbtest uses
// while the live fixtures are not tracked on main.
package authtest

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
)

// Stub token strings of tokens.json.
const (
	TokenT1Admin    = "tok-t1-admin"
	TokenT1QA       = "tok-t1-qa"
	TokenT1Approver = "tok-t1-approver"
	TokenT1Viewer   = "tok-t1-viewer"
	TokenT1Loom     = "tok-t1-loom"
	TokenT2QA       = "tok-t2-qa"
	TokenExpired    = "tok-expired"
)

// Ids of the seeded projects.
const (
	ProjectHOS   = "p-hos"
	ProjectLoom  = "p-loom"
	ProjectOther = "p-other"
)

// fixturePath returns the first existing path of name in the live fixtures
// directory or the spec pack copy.
func fixturePath(t testing.TB, name string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("authtest: cannot locate the repository root")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
	for _, rel := range []string{filepath.Join("fixtures", "data", name), filepath.Join("FORGEQA", "spec", "fixtures", name)} {
		p := filepath.Join(root, rel)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Fatalf("authtest: %s not found under fixtures/data or FORGEQA/spec/fixtures", name)
	return ""
}

// Unpacker returns the stub unpacker over tokens.json.
func Unpacker(t testing.TB) *auth.StubUnpacker {
	t.Helper()
	u, err := auth.NewStubUnpacker(fixturePath(t, "tokens.json"))
	if err != nil {
		t.Fatalf("authtest: %v", err)
	}
	return u
}

// Directory returns an in-memory directory of the seeded projects.
func Directory(t testing.TB) *auth.MemoryDirectory {
	t.Helper()
	d, err := auth.NewMemoryDirectoryFromSeed(fixturePath(t, "seed-projects.json"))
	if err != nil {
		t.Fatalf("authtest: %v", err)
	}
	return d
}

// TokensFile returns the path of tokens.json, for tests that start the stub server.
func TokensFile(t testing.TB) string { return fixturePath(t, "tokens.json") }

// SeedFile returns the path of seed-projects.json.
func SeedFile(t testing.TB) string { return fixturePath(t, "seed-projects.json") }
