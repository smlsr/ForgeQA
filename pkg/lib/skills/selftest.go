package skills

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const maxFixtureFile = 4 << 20

// SelfTest runs selfTest.command against selfTest.fixture in a sandbox and
// reduces it to a SuiteResult: pass when the command's outcome is the one
// selfTest.expect names (exit 0 for pass, non-zero for fail).
func (rt *Runtime) SelfTest(ctx context.Context, skill common.SkillManifest) (common.SuiteResult, error) {
	rep, err := rt.SelfTestReport(ctx, skill)
	return rep.Suite, err
}

// SelfTestReport is SelfTest with the command's output.
func (rt *Runtime) SelfTestReport(ctx context.Context, skill common.SkillManifest) (Report, error) {
	sk, err := rt.resolve(ctx, skill.Key)
	if err != nil {
		return Report{}, err
	}
	if err := rt.reg.verify(ctx, sk); err != nil {
		return Report{}, err
	}
	m := sk.Manifest
	st := m.SelfTest
	if st == nil {
		return Report{}, invalid("skill %s has no selfTest", m.Key)
	}
	fixture, err := checkRelPath("selfTest.fixture", st.Fixture)
	if err != nil {
		return Report{}, err
	}
	root := rt.opts.RepoRoot
	if root == "" {
		root = "."
	}
	src := filepath.Join(root, filepath.FromSlash(fixture))
	if fi, err := os.Stat(src); err != nil || !fi.IsDir() {
		return Report{}, invalid("selfTest.fixture %q is not a folder under %s", st.Fixture, root)
	}

	began := time.Now()
	scope := ScopeFrom(ctx)
	session, err := rt.startSession(ctx, m, scope, common.SandboxSpec{WriteScope: common.WriteScope{Allow: []string{"**"}}})
	if err != nil {
		return Report{}, err
	}
	defer func() { _ = session.Close(context.WithoutCancel(ctx)) }()
	if err := copyFixture(ctx, session, src, fixture); err != nil {
		return Report{}, err
	}

	opts := common.ExecOptions{Cwd: fixture}
	if t := m.Execution.TimeoutMinutes; t > 0 {
		opts.TimeoutSec = t * 60
	}
	out, err := session.Exec(ctx, []string{"sh", "-c", st.Command}, opts)
	rep := Report{ExitCode: out.ExitCode, Stdout: tail(out.Stdout, outputTail), Stderr: tail(out.Stderr, outputTail)}
	if err != nil {
		rep.Suite = common.SuiteResult{SkillKey: m.Key, Status: common.TestStatusError, DurationMs: ms(time.Since(began))}
		return rep, fmt.Errorf("skills: self-test of %s: %w", m.Key, err)
	}
	want := st.Expect == "pass"
	status := common.TestStatusPass
	if (out.ExitCode == 0) != want {
		status = common.TestStatusFail
	}
	dur := ms(time.Since(began))
	rep.Suite = common.SuiteResult{
		SkillKey: m.Key, Status: status, DurationMs: dur,
		Tests: []common.TestResult{{ID: "selftest/" + m.Key, Name: "selftest " + m.Key, Status: status, DurationMs: dur}},
	}
	rt.opts.Logger.Info().Str("skill_key", m.Key).Str("status", string(status)).Int("exit_code", out.ExitCode).Msg("skill_selftest")
	return rep, nil
}

// copyFixture writes every file under src into the session at rel/….
func copyFixture(ctx context.Context, s ports.Session, src, rel string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != src && skippedDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if fi.Size() > maxFixtureFile {
			return invalid("fixture file %s is larger than %d bytes", p, maxFixtureFile)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(src, p)
		return s.WriteFile(ctx, path.Join(rel, filepath.ToSlash(r)), b)
	})
}
