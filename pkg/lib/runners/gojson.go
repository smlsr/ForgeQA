package runners

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// BuildFailedName is the name of the synthetic test a package that failed
// without a failing test (a compile error, a panic in init) is reported as.
const BuildFailedName = "[package failed]"

type goEvent struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Output  string  `json:"Output"`
	Elapsed float64 `json:"Elapsed"`
}

// GoTestJSON converts the stdout of `go test -json` into test cases. Lines
// that are not JSON events (a compiler message printed before the stream) are
// attached to the package they precede. A package that fails without any
// failing test yields one [BuildFailedName] case with status error, so a
// broken build is never read as an empty, green run.
func GoTestJSON(stdout []byte) []TestCase {
	type key struct{ pkg, test string }
	type state struct {
		out    strings.Builder
		action string
		secs   float64
	}
	var order []key
	states := map[key]*state{}
	pkgFailed := map[string]bool{}
	pkgHasTest := map[string]bool{}
	pkgNoise := map[string]*strings.Builder{}
	var pkgOrder []string
	get := func(k key) *state {
		s, ok := states[k]
		if !ok {
			s = &state{}
			states[k] = s
			if k.test != "" {
				order = append(order, k)
			}
		}
		return s
	}
	var stray strings.Builder
	sc := bufio.NewScanner(bytes.NewReader(stdout))
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		var ev goEvent
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if err := json.Unmarshal(line, &ev); err != nil || ev.Action == "" {
			stray.Write(line)
			stray.WriteByte('\n')
			continue
		}
		if ev.Package != "" {
			if _, ok := pkgNoise[ev.Package]; !ok {
				pkgNoise[ev.Package] = &strings.Builder{}
				pkgOrder = append(pkgOrder, ev.Package)
			}
			if stray.Len() > 0 {
				pkgNoise[ev.Package].WriteString(stray.String())
				stray.Reset()
			}
		}
		k := key{ev.Package, ev.Test}
		s := get(k)
		switch ev.Action {
		case "output":
			s.out.WriteString(ev.Output)
			if ev.Test == "" {
				pkgNoise[ev.Package].WriteString(ev.Output)
			}
		case "pass", "fail", "skip":
			s.action, s.secs = ev.Action, ev.Elapsed
			if ev.Test != "" {
				pkgHasTest[ev.Package] = true
			} else if ev.Action == "fail" {
				pkgFailed[ev.Package] = true
			}
		}
	}
	var out []TestCase
	for _, k := range order {
		s := states[k]
		if s.action == "" {
			continue
		}
		c := TestCase{Class: k.pkg, Name: k.test, DurationMs: int64(s.secs * 1000)}
		switch s.action {
		case "pass":
			c.Status = common.TestStatusPass
		case "skip":
			c.Status, c.Message = common.TestStatusSkipped, goMessage(s.out.String())
		default:
			c.Status, c.Message = common.TestStatusFail, goMessage(s.out.String())
		}
		out = append(out, c)
	}
	for _, p := range pkgOrder {
		if !pkgFailed[p] {
			continue
		}
		failedTest := false
		for _, c := range out {
			if c.Class == p && c.Status == common.TestStatusFail {
				failedTest = true
				break
			}
		}
		if failedTest {
			continue
		}
		out = append(out, TestCase{Class: p, Name: BuildFailedName, Status: common.TestStatusError, Message: goMessage(pkgNoise[p].String())})
	}
	return out
}

func goMessage(out string) string {
	var keep []string
	for _, l := range strings.Split(out, "\n") {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "=== ") || strings.HasPrefix(t, "--- ") || t == "PASS" || t == "FAIL" {
			continue
		}
		keep = append(keep, strings.TrimRight(l, " \t\r"))
	}
	return truncate(strings.TrimSpace(strings.Join(keep, "\n")))
}
