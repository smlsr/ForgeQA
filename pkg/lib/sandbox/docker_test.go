package sandbox

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// fakeEngine is just enough of the Docker Engine API for the docker sandbox:
// it records what the sandbox asked for and answers exec calls from a script.
type fakeEngine struct {
	mu        sync.Mutex
	srv       *httptest.Server
	images    map[string]bool
	pulled    []string
	pullError string
	calls     []string
	bodies    map[string]map[string]any
	removed   []string
	execs     map[string]*execRec
	seq       int
	proxyLogs string
	failOn    string
	respond   func(argv []string, stdin []byte) (stdout, stderr string, code int)
	block     bool
}

type execRec struct {
	Cmd   []string
	Env   []string
	Dir   string
	Stdin []byte
	body  map[string]any
	code  int
}

func newFakeEngine(t *testing.T) *fakeEngine {
	t.Helper()
	f := &fakeEngine{images: map[string]bool{"skill-go:1": true, egressTestRef: true}, bodies: map[string]map[string]any{}, execs: map[string]*execRec{}}
	f.respond = defaultResponder
	f.proxyLogs = listening
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

const (
	egressTestRef = "forge-qa/qa-egress:test"
	listening     = `{"level":"info","message":"egress_listening"}` + "\n"
)

func (f *fakeEngine) sandbox(t *testing.T, opts Options) ports.Sandbox {
	t.Helper()
	opts.Docker.Host = "tcp://" + f.srv.Listener.Addr().String()
	opts.Docker.EgressImage = egressTestRef
	sb, err := NewDocker(opts)
	if err != nil {
		t.Fatal(err)
	}
	return sb
}

func defaultResponder(argv []string, stdin []byte) (string, string, int) {
	switch argv[0] {
	case "sh":
		script := argv[2]
		if strings.Contains(script, "git clone") || strings.Contains(script, "git init") {
			return "abc123\n", "", 0
		}
	case "realpath":
		var out bytes.Buffer
		for _, p := range argv[len(argv)-lastDash(argv):] {
			out.WriteString(strings.TrimPrefix(path.Clean(p), "/workspace/"))
			out.WriteByte(0)
		}
		return out.String(), "", 0
	}
	return "", "", 0
}

func lastDash(argv []string) int {
	for i, a := range argv {
		if a == "--" {
			return len(argv) - i - 1
		}
	}
	return 0
}

func frame(stream byte, s string) []byte {
	b := make([]byte, 8, 8+len(s))
	b[0] = stream
	binary.BigEndian.PutUint32(b[4:], uint32(len(s)))
	return append(b, s...)
}

func (f *fakeEngine) record(r *http.Request) {
	f.calls = append(f.calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/"+apiVersion))
}

func (f *fakeEngine) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(r)
	p := strings.TrimPrefix(r.URL.Path, "/"+apiVersion)
	var body map[string]any
	if r.Body != nil && r.Method == http.MethodPost {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	switch {
	case p == "/_ping":
		reply(200, nil)
	case strings.HasPrefix(p, "/images/create"):
		ref := r.URL.Query().Get("fromImage")
		f.pulled = append(f.pulled, ref)
		w.WriteHeader(200)
		_, _ = io.WriteString(w, `{"status":"Pulling"}`+"\n")
		if f.pullError != "" {
			_, _ = io.WriteString(w, fmt.Sprintf(`{"error":%q}`+"\n", f.pullError))
			return
		}
		f.images[ref] = true
	case strings.HasPrefix(p, "/images/") && strings.HasSuffix(p, "/json"):
		ref := strings.TrimSuffix(strings.TrimPrefix(p, "/images/"), "/json")
		if f.images[ref] {
			reply(200, map[string]any{})
		} else {
			reply(404, map[string]any{"message": "no such image"})
		}
	case p == "/networks/create":
		f.bodies["network"] = body
		reply(201, map[string]any{"Id": "net-1"})
	case strings.HasPrefix(p, "/networks/") && strings.HasSuffix(p, "/connect"):
		f.bodies["connect:"+strings.TrimSuffix(strings.TrimPrefix(p, "/networks/"), "/connect")] = body
		reply(200, nil)
	case r.Method == http.MethodDelete && strings.HasPrefix(p, "/networks/"):
		f.removed = append(f.removed, "network:"+strings.TrimPrefix(p, "/networks/"))
		reply(204, nil)
	case p == "/containers/create":
		name := r.URL.Query().Get("name")
		if f.failOn != "" && strings.HasPrefix(name, f.failOn) {
			reply(500, map[string]any{"message": "boom"})
			return
		}
		f.bodies[strings.SplitN(name, "-", 3)[1]] = body
		reply(201, map[string]any{"Id": name})
	case strings.HasSuffix(p, "/start") && strings.HasPrefix(p, "/containers/"):
		reply(204, nil)
	case strings.HasSuffix(p, "/logs"):
		w.WriteHeader(200)
		if strings.Contains(p, "qa-egress") {
			_, _ = w.Write(frame(1, f.proxyLogs))
		}
	case r.Method == http.MethodDelete && strings.HasPrefix(p, "/containers/"):
		f.removed = append(f.removed, "container:"+strings.TrimPrefix(p, "/containers/"))
		reply(204, nil)
	case strings.HasSuffix(p, "/exec") && strings.HasPrefix(p, "/containers/"):
		f.seq++
		id := fmt.Sprintf("exec-%d", f.seq)
		rec := &execRec{Dir: fmt.Sprint(body["WorkingDir"]), body: body}
		for _, c := range body["Cmd"].([]any) {
			rec.Cmd = append(rec.Cmd, c.(string))
		}
		if envs, ok := body["Env"].([]any); ok {
			for _, e := range envs {
				rec.Env = append(rec.Env, e.(string))
			}
		}
		f.execs[id] = rec
		reply(201, map[string]any{"Id": id})
	case strings.HasPrefix(p, "/exec/") && strings.HasSuffix(p, "/start"):
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/exec/"), "/start")
		f.mu.Unlock()
		f.serveExec(w, id)
		f.mu.Lock()
	case strings.HasPrefix(p, "/exec/") && strings.HasSuffix(p, "/json"):
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/exec/"), "/json")
		reply(200, map[string]any{"Running": false, "ExitCode": f.execs[id].code})
	default:
		reply(404, map[string]any{"message": "unhandled " + r.Method + " " + p})
	}
}

func (f *fakeEngine) serveExec(w http.ResponseWriter, id string) {
	f.mu.Lock()
	rec := f.execs[id]
	block := f.block
	f.mu.Unlock()
	conn, buf, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	_, _ = io.WriteString(conn, "HTTP/1.1 101 UPGRADED\r\nContent-Type: application/vnd.docker.raw-stream\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
	if block {
		_, _ = io.Copy(io.Discard, buf)
		return
	}
	if rec.body["AttachStdin"] == true {
		rec.Stdin, _ = io.ReadAll(buf)
	}
	stdout, stderr, code := f.respond(rec.Cmd, rec.Stdin)
	f.mu.Lock()
	rec.code = code
	f.mu.Unlock()
	if stdout != "" {
		_, _ = conn.Write(frame(1, stdout))
	}
	if stderr != "" {
		_, _ = conn.Write(frame(2, stderr))
	}
}

func (f *fakeEngine) hasCall(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func (f *fakeEngine) execsWith(first string) []*execRec {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*execRec
	for i := 1; i <= f.seq; i++ {
		if r := f.execs[fmt.Sprintf("exec-%d", i)]; r != nil && r.Cmd[0] == first {
			out = append(out, r)
		}
	}
	return out
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%v is not an object", v)
	}
	return m
}

func strs(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func startFake(t *testing.T, f *fakeEngine, opts Options, ctx context.Context, spec common.SandboxSpec) *Session {
	t.Helper()
	if spec.Image == "" {
		spec.Image = "skill-go:1"
	}
	s, err := f.sandbox(t, opts).Start(ctx, spec)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return s.(*Session)
}

func TestDocker_AC1_startBuildsAHardenedIsolatedSandbox(t *testing.T) {
	f := newFakeEngine(t)
	skills, repo := t.TempDir(), fixtureRepo(t)
	ctx := WithRun(context.Background(), RunInfo{RunID: "01RUN", ProjectID: "01P"})
	s := startFake(t, f, Options{}, ctx, common.SandboxSpec{
		RepoURL: repo, Ref: "main", MemMiB: 512, CPUMilli: 1500, EgressAllow: []string{"proxy.golang.org", "*.corp.example"},
		WriteScope: testsOnly(), Env: map[string]string{"MODE": "ci"},
		Mounts: []common.SandboxMount{{Source: skills, Target: "/skills", ReadOnly: true}},
	})

	net := f.bodies["network"]
	if net["Internal"] != true || asMap(t, net["Labels"])["qa-run"] != "01RUN" {
		t.Errorf("network = %v, want an internal network labelled with the run", net)
	}
	proxy := f.bodies["egress"]
	if !strings.Contains(strings.Join(strs(proxy["Env"]), " "), "QA_SANDBOX_EGRESS_ALLOW=proxy.golang.org,*.corp.example") {
		t.Errorf("proxy env = %v", proxy["Env"])
	}
	if !f.hasCall("POST /networks/bridge/connect") {
		t.Error("the proxy was not attached to the bridge network")
	}
	box := f.bodies["sbx"]
	hc := asMap(t, box["HostConfig"])
	if box["User"] != "10001:10001" || hc["ReadonlyRootfs"] != true || fmt.Sprint(strs(hc["CapDrop"])) != "[ALL]" || fmt.Sprint(strs(hc["SecurityOpt"])) != "[no-new-privileges]" {
		t.Errorf("sandbox is not hardened: user %v, host config %v", box["User"], hc)
	}
	if hc["Memory"] != float64(512<<20) || hc["MemorySwap"] != float64(512<<20) || hc["NanoCpus"] != float64(1_500_000_000) || hc["PidsLimit"] != float64(pidsLimit) {
		t.Errorf("limits = %v", hc)
	}
	if hc["NetworkMode"] != "qa-sandbox-"+s.id {
		t.Errorf("NetworkMode = %v, want only the session's internal network", hc["NetworkMode"])
	}
	tmpfs := asMap(t, hc["Tmpfs"])
	for _, p := range []string{"/workspace", "/tmp", "/run/secrets"} {
		if _, ok := tmpfs[p]; !ok {
			t.Errorf("no tmpfs at %s", p)
		}
	}
	if !strings.Contains(tmpfs["/run/secrets"].(string), "mode=0700") || !strings.Contains(tmpfs["/workspace"].(string), "uid=10001") {
		t.Errorf("tmpfs options = %v", tmpfs)
	}
	binds := strings.Join(strs(hc["Binds"]), " ")
	if !strings.Contains(binds, skills+":/skills:ro") || !strings.Contains(binds, repo+":"+repoMountDir+":ro") {
		t.Errorf("binds = %s", binds)
	}
	labels := asMap(t, box["Labels"])
	if labels["qa-run"] != "01RUN" || labels["forge-qa.run"] != "01RUN" {
		t.Errorf("labels = %v", labels)
	}
	if _, ok := box["Env"]; ok {
		t.Errorf("the container carries env at create time: %v", box["Env"])
	}
	clone := f.execsWith("sh")
	var cloneScript string
	for _, e := range clone {
		if strings.Contains(e.Cmd[2], "git clone") {
			cloneScript = e.Cmd[2] + " " + strings.Join(e.Cmd[4:], " ")
		}
	}
	if !strings.Contains(cloneScript, "file://"+repoMountDir) || !strings.Contains(cloneScript, "main") {
		t.Errorf("clone = %q, want the mounted repo at ref main", cloneScript)
	}

	if _, err := s.Exec(ctx, []string{"go", "version"}, common.ExecOptions{Cwd: "tests"}); err != nil {
		t.Fatal(err)
	}
	e := f.execsWith("go")[0]
	env := strings.Join(e.Env, " ")
	if e.Dir != "/workspace/tests" || !strings.Contains(env, "HTTPS_PROXY=http://qa-egress:3128") || !strings.Contains(env, "MODE=ci") || !strings.Contains(env, "HOME=/tmp") {
		t.Errorf("exec dir %q env %v", e.Dir, e.Env)
	}

	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{"container:qa-sbx-" + s.id, "container:qa-egress-" + s.id, "network:net-1"}
	if fmt.Sprint(f.removed) != fmt.Sprint(want) {
		t.Errorf("removed = %v, want %v", f.removed, want)
	}
}

func TestDocker_startFailureCleansUp(t *testing.T) {
	f := newFakeEngine(t)
	f.failOn = "qa-sbx-"
	_, err := f.sandbox(t, Options{}).Start(context.Background(), common.SandboxSpec{Image: "skill-go:1"})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Start = %v", err)
	}
	got := strings.Join(f.removed, " ")
	if !strings.Contains(got, "container:qa-egress-") || !strings.Contains(got, "network:net-1") {
		t.Errorf("removed after a failed Start = %v, want the proxy and the network gone", f.removed)
	}
}

func TestDocker_pullPolicies(t *testing.T) {
	cases := []struct {
		policy  string
		have    bool
		pulled  bool
		wantErr error
	}{
		{"", true, false, nil},
		{PullIfNotPresent, false, true, nil},
		{PullAlways, true, true, nil},
		{PullNever, true, false, nil},
		{PullNever, false, false, ports.ErrNotFound},
		{"sometimes", true, false, ports.ErrInvalid},
	}
	for _, c := range cases {
		f := newFakeEngine(t)
		f.images["img:1"] = c.have
		sb := f.sandbox(t, Options{Docker: DockerOptions{PullPolicy: c.policy}})
		s, err := sb.Start(context.Background(), common.SandboxSpec{Image: "img:1"})
		if !errors.Is(err, c.wantErr) && !(c.wantErr == nil && err == nil) {
			t.Errorf("policy %q have=%v: Start = %v, want %v", c.policy, c.have, err, c.wantErr)
		}
		if err == nil {
			_ = s.Close(context.Background())
		}
		pulled := false
		for _, p := range f.pulled {
			pulled = pulled || p == "img:1"
		}
		if pulled != c.pulled {
			t.Errorf("policy %q have=%v: pulled = %v, want %v", c.policy, c.have, pulled, c.pulled)
		}
	}
	f := newFakeEngine(t)
	f.images["img:1"] = false
	f.pullError = "denied: requested access to the resource is denied"
	if _, err := f.sandbox(t, Options{}).Start(context.Background(), common.SandboxSpec{Image: "img:1"}); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Errorf("pull stream error = %v", err)
	}
	f = newFakeEngine(t)
	f.images[egressTestRef] = false
	f.pullError = "not found"
	if _, err := f.sandbox(t, Options{}).Start(context.Background(), common.SandboxSpec{Image: "skill-go:1"}); err == nil || !strings.Contains(err.Error(), "images/qa-egress/Dockerfile") {
		t.Errorf("missing egress image = %v, want the build hint", err)
	}
}

func TestDocker_AC4_timeoutKillsAndRemovesTheContainers(t *testing.T) {
	f := newFakeEngine(t)
	s := startFake(t, f, Options{TimeoutUnit: 150 * time.Millisecond}, context.Background(), common.SandboxSpec{TimeoutMin: 1, WriteScope: testsOnly()})
	f.mu.Lock()
	f.block = true
	f.mu.Unlock()
	out, err := s.Exec(context.Background(), []string{"sleep", "60"}, common.ExecOptions{})
	if !errors.Is(err, ErrTimeout) || out.ExitCode != -1 {
		t.Fatalf("Exec = exit %d, %v; want -1, ErrTimeout", out.ExitCode, err)
	}
	f.mu.Lock()
	got := strings.Join(f.removed, " ")
	f.mu.Unlock()
	for _, want := range []string{"container:qa-sbx-" + s.id, "container:qa-egress-" + s.id, "network:net-1"} {
		if !strings.Contains(got, want) {
			t.Errorf("removed = %q, lacks %s", got, want)
		}
	}
	if _, err := s.Exec(context.Background(), []string{"true"}, common.ExecOptions{}); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("Exec after timeout = %v, want ErrClosed", err)
	}
}

func TestDocker_cancelledExecKillsTheSession(t *testing.T) {
	f := newFakeEngine(t)
	s := startFake(t, f, Options{}, context.Background(), common.SandboxSpec{WriteScope: testsOnly()})
	f.mu.Lock()
	f.block = true
	f.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := s.Exec(ctx, []string{"sleep", "60"}, common.ExecOptions{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Exec = %v, want the context error", err)
	}
	if !s.isFinished() {
		t.Error("a cancelled command must end the session: the engine cannot signal one exec")
	}
}

func TestDocker_stdinStdoutStderrAndExitCode(t *testing.T) {
	f := newFakeEngine(t)
	f.respond = func(argv []string, stdin []byte) (string, string, int) {
		switch {
		case argv[0] == "sh" && strings.Contains(argv[2], "cat > "):
			return "", "", 0
		case argv[0] == "sh" && strings.Contains(argv[2], "test -f"):
			return "file body", "", 0
		case argv[0] == "make":
			return "out\n", "err\n", 7
		}
		return defaultResponder(argv, stdin)
	}
	s := startFake(t, f, Options{}, context.Background(), common.SandboxSpec{WriteScope: testsOnly()})
	if err := s.WriteFile(context.Background(), "tests/a.txt", []byte("payload")); err != nil {
		t.Fatal(err)
	}
	var wrote *execRec
	for _, e := range f.execsWith("sh") {
		if strings.Contains(e.Cmd[2], "cat > ") && string(e.Stdin) == "payload" {
			wrote = e
		}
	}
	if wrote == nil || wrote.Cmd[len(wrote.Cmd)-1] != "tests/a.txt" {
		t.Errorf("WriteFile did not stream the data to tests/a.txt: %+v", wrote)
	}
	if got := mustRead(t, s, "tests/a.txt"); got != "file body" {
		t.Errorf("ReadFile = %q", got)
	}
	out, err := s.Exec(context.Background(), []string{"make"}, common.ExecOptions{})
	if err != nil && !errors.Is(err, ports.ErrPolicyDenied) {
		t.Fatal(err)
	}
	if out.ExitCode != 7 || out.Stdout != "out\n" || out.Stderr != "err\n" {
		t.Errorf("Exec = %+v, want exit 7, stdout out, stderr err", out)
	}
}

func TestDocker_realpathsNeedCoreutils(t *testing.T) {
	f := newFakeEngine(t)
	s := startFake(t, f, Options{}, context.Background(), common.SandboxSpec{WriteScope: testsOnly()})
	f.respond = func(argv []string, _ []byte) (string, string, int) {
		if argv[0] == "realpath" {
			return "", "realpath: unrecognized option '--relative-to=/workspace'", 1
		}
		return "", "", 0
	}
	err := s.WriteFile(context.Background(), "tests/a.txt", nil)
	if err == nil || !strings.Contains(err.Error(), "GNU coreutils") {
		t.Errorf("WriteFile with a busybox realpath = %v, want a coreutils hint", err)
	}
}

func TestDocker_closeRelaysDeniedHostsToTheSessionLog(t *testing.T) {
	f := newFakeEngine(t)
	f.proxyLogs = listening +
		`{"level":"warn","host":"example.com","method":"CONNECT","message":"egress_denied"}` + "\n" +
		`not json` + "\n"
	var lc logCapture
	ctx := WithRun(lc.ctx(t), RunInfo{RunID: "01RUN"})
	s := startFake(t, f, Options{}, ctx, common.SandboxSpec{WriteScope: testsOnly()})
	if got, err := s.EgressLog(ctx); err != nil || !strings.Contains(got, "example.com") {
		t.Errorf("EgressLog = %q, %v", got, err)
	}
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lc.String(), `"message":"sandbox_egress_denied"`) || !strings.Contains(lc.String(), `"host":"example.com"`) || !strings.Contains(lc.String(), `"run_id":"01RUN"`) {
		t.Errorf("session log lacks the relayed denial:\n%s", lc.String())
	}
}

func TestDocker_workspaceMountReplacesTheTmpfs(t *testing.T) {
	f := newFakeEngine(t)
	ws := t.TempDir()
	_ = startFake(t, f, Options{}, context.Background(), common.SandboxSpec{
		Mounts: []common.SandboxMount{{Source: ws, Target: "/workspace"}}, WriteScope: testsOnly(),
	})
	tmpfs := asMap(t, asMap(t, f.bodies["sbx"]["HostConfig"])["Tmpfs"])
	if _, ok := tmpfs["/workspace"]; ok {
		t.Error("a host workspace mount must replace the workspace tmpfs")
	}
	sb := f.sandbox(t, Options{})
	if _, err := sb.Start(context.Background(), common.SandboxSpec{Image: "skill-go:1", RepoURL: fixtureRepo(t), Mounts: []common.SandboxMount{{Source: ws, Target: "/workspace"}}}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("workspace mount plus repoUrl = %v, want ErrInvalid", err)
	}
}

func TestDocker_mountValidation(t *testing.T) {
	f := newFakeEngine(t)
	sb := f.sandbox(t, Options{})
	dir := t.TempDir()
	for name, m := range map[string]common.SandboxMount{
		"relative target": {Source: dir, Target: "skills"},
		"root target":     {Source: dir, Target: "/"},
		"relative source": {Source: "skills", Target: "/skills"},
		"proc":            {Source: dir, Target: "/proc/x"},
		"secrets":         {Source: dir, Target: "/run/secrets"},
		"repo mount":      {Source: dir, Target: repoMountDir},
		"missing source":  {Source: dir + "/nope", Target: "/skills"},
		"bind injection":  {Source: dir + ":/etc", Target: "/skills"},
	} {
		if _, err := sb.Start(context.Background(), common.SandboxSpec{Image: "skill-go:1", Mounts: []common.SandboxMount{m}}); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: Start = %v, want ErrInvalid", name, err)
		}
	}
	two := []common.SandboxMount{{Source: dir, Target: "/a"}, {Source: dir, Target: "/a/"}}
	if _, err := sb.Start(context.Background(), common.SandboxSpec{Image: "skill-go:1", Mounts: two}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("duplicate target = %v, want ErrInvalid", err)
	}
}

func TestDocker_engineDown(t *testing.T) {
	sb, err := NewDocker(Options{Docker: DockerOptions{Host: "tcp://127.0.0.1:1"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sb.Start(context.Background(), common.SandboxSpec{Image: "x"}); err == nil || !strings.Contains(err.Error(), "docker is not reachable") {
		t.Errorf("Start = %v", err)
	}
	if _, err := NewDocker(Options{Docker: DockerOptions{Host: "ftp://x"}}); err == nil {
		t.Error("an unsupported docker host scheme must fail")
	}
	if _, err := NewDocker(Options{Docker: DockerOptions{Host: "unix:///nonexistent.sock"}}); err != nil {
		t.Errorf("constructing must not contact the engine: %v", err)
	}
}

func TestDocker_demux(t *testing.T) {
	var in bytes.Buffer
	in.Write(frame(1, "hello "))
	in.Write(frame(2, "oops"))
	in.Write(frame(0, "stdin echo"))
	in.Write(frame(1, "world"))
	var out, errb bytes.Buffer
	if err := demux(&in, &out, &errb); !errors.Is(err, io.EOF) {
		t.Fatalf("demux = %v, want EOF", err)
	}
	if out.String() != "hello world" || errb.String() != "oops" {
		t.Errorf("stdout %q stderr %q", out.String(), errb.String())
	}
	trunc := bytes.NewReader(append(frame(1, "abcdef")[:10], 0))
	if err := demux(trunc, io.Discard, io.Discard); !errors.Is(err, io.EOF) {
		t.Errorf("truncated frame = %v, want EOF", err)
	}
}

func TestDocker_apiErrors(t *testing.T) {
	f := newFakeEngine(t)
	c, err := newDockerClient("tcp://" + f.srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	err = c.do(context.Background(), http.MethodGet, "/unknown", nil, nil, nil)
	if !isNotFound(err) || !strings.Contains(err.Error(), "unhandled") {
		t.Errorf("do = %v", err)
	}
	if ids, err := c.listContainers(context.Background(), "qa-run=x"); err == nil {
		t.Errorf("listContainers against an engine without the route = %v, %v", ids, err)
	}
	if err := c.removeContainer(context.Background(), "gone"); err != nil {
		t.Errorf("removing a container: %v", err)
	}
	_ = os.Getenv
}
