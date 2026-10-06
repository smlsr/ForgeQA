package portstest

import (
	"bytes"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func startSession(t T, sb ports.Sandbox) ports.Session {
	t.Helper()
	s, err := sb.Start(ctx(), common.SandboxSpec{Image: "skill-base", WriteScope: common.WriteScope{Allow: []string{"tests/**"}}})
	fatalIf(t, err, "Start")
	return s
}

// SandboxSuite runs the Sandbox and Session conformance cases.
func SandboxSuite(t T, newSandbox func() ports.Sandbox) {
	t.Helper()
	run(t, "write_then_read_round_trips", func(t T) {
		s := startSession(t, newSandbox())
		fatalIf(t, s.WriteFile(ctx(), "tests/a_test.go", []byte("package a")), "WriteFile")
		got, err := s.ReadFile(ctx(), "tests/a_test.go")
		fatalIf(t, err, "ReadFile")
		if !bytes.Equal(got, []byte("package a")) {
			t.Errorf("ReadFile = %q", got)
		}
	})
	run(t, "read_missing_file_is_not_found", func(t T) {
		_, err := startSession(t, newSandbox()).ReadFile(ctx(), "tests/none.go")
		wantErr(t, err, ports.ErrNotFound, "ReadFile(missing)")
	})
	run(t, "exec_returns_a_result_not_an_error_for_exit_zero", func(t T) {
		out, err := startSession(t, newSandbox()).Exec(ctx(), []string{"true"}, common.ExecOptions{})
		fatalIf(t, err, "Exec")
		if out.ExitCode != 0 {
			t.Errorf("ExitCode = %d, want 0", out.ExitCode)
		}
	})
	run(t, "diff_reports_written_files_as_added", func(t T) {
		s := startSession(t, newSandbox())
		fatalIf(t, s.WriteFile(ctx(), "tests/new_test.go", []byte("package a")), "WriteFile")
		d, err := s.Diff(ctx())
		fatalIf(t, err, "Diff")
		var added []string
		for _, f := range d.Files {
			if f.Status == "added" {
				added = append(added, f.Path)
			}
		}
		if !contains(added, "tests/new_test.go") {
			t.Errorf("Diff added = %v, want tests/new_test.go", added)
		}
	})
	run(t, "collect_returns_files_matching_a_glob", func(t T) {
		s := startSession(t, newSandbox())
		fatalIf(t, s.WriteFile(ctx(), "tests/out/report.xml", []byte("<x/>")), "WriteFile xml")
		fatalIf(t, s.WriteFile(ctx(), "tests/out/log.txt", []byte("log")), "WriteFile txt")
		got, err := s.Collect(ctx(), []string{"tests/out/*.xml"})
		fatalIf(t, err, "Collect")
		if len(got) != 1 || got[0].Path != "tests/out/report.xml" || got[0].Bytes != 4 || got[0].SHA256 == "" {
			t.Errorf("Collect = %+v, want only tests/out/report.xml with size and sha256", got)
		}
	})
	run(t, "use_after_close_is_refused", func(t T) {
		s := startSession(t, newSandbox())
		fatalIf(t, s.Close(ctx()), "Close")
		wantErr(t, s.WriteFile(ctx(), "tests/x", nil), ports.ErrClosed, "WriteFile after Close")
		_, err := s.Exec(ctx(), []string{"true"}, common.ExecOptions{})
		wantErr(t, err, ports.ErrClosed, "Exec after Close")
	})
}
