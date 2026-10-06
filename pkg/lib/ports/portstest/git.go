package portstest

import (
	"os"
	"path/filepath"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// GitSuite runs the Git conformance cases. repoURL must be a repository newGit can clone.
func GitSuite(t T, newGit func() ports.Git, repoURL string) {
	t.Helper()
	clone := func(t T, g ports.Git, base string) string {
		t.Helper()
		dir := filepath.Join(base, "work")
		fatalIf(t, g.Clone(ctx(), repoURL, dir, "main"), "Clone")
		return dir
	}
	touch := func(t T, dir, name string) {
		t.Helper()
		fatalIf(t, os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600), "write "+name)
	}
	tmp := func(t T) string {
		if tt, ok := t.(interface{ TempDir() string }); ok {
			return tt.TempDir()
		}
		dir, err := os.MkdirTemp("", "portstest-git-")
		fatalIf(t, err, "MkdirTemp")
		return dir
	}
	run(t, "head_sha_after_clone_is_not_empty", func(t T) {
		g := newGit()
		sha, err := g.HeadSha(ctx(), clone(t, g, tmp(t)))
		fatalIf(t, err, "HeadSha")
		if sha == "" {
			t.Errorf("HeadSha is empty after Clone")
		}
	})
	run(t, "head_sha_outside_a_repository_fails", func(t T) {
		if _, err := newGit().HeadSha(ctx(), filepath.Join(tmp(t), "not-a-repo")); err == nil {
			t.Fatalf("HeadSha of a directory that is not a repository returned no error")
		}
	})
	run(t, "commit_with_nothing_staged_is_refused", func(t T) {
		g := newGit()
		_, err := g.Commit(ctx(), clone(t, g, tmp(t)), "empty", nil)
		wantErr(t, err, ports.ErrNothingToCommit, "Commit(nothing staged)")
	})
	run(t, "commit_moves_head_and_trailers_mark_self_commits", func(t T) {
		g := newGit()
		dir := clone(t, g, tmp(t))
		before, err := g.HeadSha(ctx(), dir)
		fatalIf(t, err, "HeadSha before")
		fatalIf(t, g.CreateBranch(ctx(), dir, "qa/T-1/pass1"), "CreateBranch")
		touch(t, dir, "a_test.go")
		fatalIf(t, g.Add(ctx(), dir, "a_test.go"), "Add")
		ours, err := g.Commit(ctx(), dir, "QA tests", map[string]string{"Forge-Ticket": "T-1", "Forge-QA-Pass": "1"})
		fatalIf(t, err, "Commit")
		after, err := g.HeadSha(ctx(), dir)
		fatalIf(t, err, "HeadSha after")
		if after != ours || after == before {
			t.Errorf("HEAD = %q after committing %q (was %q)", after, ours, before)
		}
		self, err := g.IsSelfCommit(ctx(), dir, ours)
		fatalIf(t, err, "IsSelfCommit")
		if !self {
			t.Errorf("a commit with the Forge-QA-Pass trailer is not reported as a self commit")
		}
		touch(t, dir, "b.txt")
		fatalIf(t, g.Add(ctx(), dir, "b.txt"), "Add b")
		theirs, err := g.Commit(ctx(), dir, "developer change", nil)
		fatalIf(t, err, "Commit b")
		self, err = g.IsSelfCommit(ctx(), dir, theirs)
		fatalIf(t, err, "IsSelfCommit b")
		if self {
			t.Errorf("a commit without the Forge-QA-Pass trailer is reported as a self commit")
		}
	})
	run(t, "diff_lists_the_committed_path", func(t T) {
		g := newGit()
		dir := clone(t, g, tmp(t))
		base, err := g.HeadSha(ctx(), dir)
		fatalIf(t, err, "HeadSha")
		touch(t, dir, "c.txt")
		fatalIf(t, g.Add(ctx(), dir, "c.txt"), "Add")
		head, err := g.Commit(ctx(), dir, "add c", nil)
		fatalIf(t, err, "Commit")
		d, err := g.Diff(ctx(), dir, base, head)
		fatalIf(t, err, "Diff")
		var paths []string
		for _, f := range d.Files {
			paths = append(paths, f.Path)
		}
		if !contains(paths, "c.txt") {
			t.Errorf("Diff files = %v, want c.txt", paths)
		}
	})
	run(t, "checkout_returns_to_the_earlier_commit", func(t T) {
		g := newGit()
		dir := clone(t, g, tmp(t))
		first, err := g.HeadSha(ctx(), dir)
		fatalIf(t, err, "HeadSha")
		touch(t, dir, "d.txt")
		fatalIf(t, g.Add(ctx(), dir, "d.txt"), "Add")
		_, err = g.Commit(ctx(), dir, "add d", nil)
		fatalIf(t, err, "Commit")
		fatalIf(t, g.Checkout(ctx(), dir, first), "Checkout")
		now, err := g.HeadSha(ctx(), dir)
		fatalIf(t, err, "HeadSha after checkout")
		if now != first {
			t.Errorf("HEAD = %q after Checkout(%q)", now, first)
		}
	})
}
