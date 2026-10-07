package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

func testProxy(t *testing.T, allow string) (addr string, logs *bytes.Buffer, p *proxy) {
	t.Helper()
	logs = &bytes.Buffer{}
	logger := zerolog.New(logs).With().Str("run_id", "RUN1").Logger()
	p = newProxy(parseAllowList(allow), logger)
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String(), logs, p
}

func connect(t *testing.T, proxyAddr, target string) (net.Conn, *bufio.Reader, *http.Response) {
	t.Helper()
	c, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_, _ = io.WriteString(c, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\n\r\n")
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	return c, br, resp
}

func lastLog(t *testing.T, logs *bytes.Buffer) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &m); err != nil {
		t.Fatalf("log line is not json: %q", logs.String())
	}
	return m
}

func TestEgress_AC3_deniesUnlistedHostAndLogsIt(t *testing.T) {
	addr, logs, _ := testProxy(t, "proxy.golang.org")
	_, _, resp := connect(t, addr, "example.com:443")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("CONNECT example.com = %d, want 403", resp.StatusCode)
	}
	m := lastLog(t, logs)
	if m["message"] != "egress_denied" || m["host"] != "example.com" || m["level"] != "warn" || m["run_id"] != "RUN1" {
		t.Errorf("denial log = %v, want warn egress_denied host=example.com run_id=RUN1", m)
	}
}

func TestEgress_AC3_connectAllowedHostTunnels(t *testing.T) {
	addr, _, p := testProxy(t, "proxy.golang.org")
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = echo.Close() })
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { defer func() { _ = c.Close() }(); _, _ = io.Copy(c, c) }()
		}
	}()
	var dialed string
	p.dial = func(ctx context.Context, network, a string) (net.Conn, error) {
		dialed = a
		var d net.Dialer
		return d.DialContext(ctx, network, echo.Addr().String())
	}
	c, br, resp := connect(t, addr, "proxy.golang.org:443")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT proxy.golang.org = %d, want 200", resp.StatusCode)
	}
	_, _ = io.WriteString(c, "ping\n")
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := br.ReadString('\n')
	if err != nil || line != "ping\n" {
		t.Fatalf("tunnel echo = %q, %v", line, err)
	}
	if dialed != "proxy.golang.org:443" {
		t.Errorf("upstream dialed %q", dialed)
	}
}

func TestEgress_AC3_plainHTTPForwardsOnlyAllowedHosts(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") }))
	t.Cleanup(up.Close)
	upHost := up.Listener.Addr().String()
	addr, logs, _ := testProxy(t, hostOnly(upHost))
	pu := "http://" + addr
	client := &http.Client{Transport: &http.Transport{Proxy: func(*http.Request) (*url.URL, error) { return url.Parse(pu) }}}
	resp, err := client.Get("http://" + upHost + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "hello" {
		t.Fatalf("allowed GET = %d %q", resp.StatusCode, body)
	}
	resp, err = client.Get("http://blocked.example/x")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("blocked GET = %d, want 403", resp.StatusCode)
	}
	if m := lastLog(t, logs); m["host"] != "blocked.example" {
		t.Errorf("denial log = %v", m)
	}
}

func TestEgress_AC3_allowListMatching(t *testing.T) {
	a := parseAllowList("proxy.golang.org, *.githubusercontent.com\n 127.0.0.1 ,")
	for host, want := range map[string]bool{
		"proxy.golang.org":                true,
		"proxy.golang.org:443":            true,
		"PROXY.golang.org.":               true,
		"example.com":                     false,
		"evilproxy.golang.org":            false,
		"raw.githubusercontent.com":       true,
		"a.b.githubusercontent.com:443":   true,
		"githubusercontent.com":           false,
		"xgithubusercontent.com":          false,
		"127.0.0.1:8080":                  true,
		"":                                false,
		"proxy.golang.org.evil.example":   false,
		"raw.githubusercontent.com.evil.": false,
	} {
		if got := a.allows(host); got != want {
			t.Errorf("allows(%q) = %v, want %v", host, got, want)
		}
	}
	if parseAllowList("").allows("example.com") {
		t.Error("empty allow-list must deny everything")
	}
}

func TestEgress_AC3_nonProxyRequestsAreRejected(t *testing.T) {
	addr, _, _ := testProxy(t, "")
	resp, err := http.Get("http://" + addr + "/anything")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("direct GET = %d, want 400", resp.StatusCode)
	}
	resp, err = http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("healthz = %d, want 200", resp.StatusCode)
	}
}

func TestEgress_AC3_runServesUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan int, 1)
	var out, errOut bytes.Buffer
	env := map[string]string{"QA_SANDBOX_EGRESS_ALLOW": "proxy.golang.org", "QA_RUN_ID": "RUN9"}
	go func() {
		done <- run(ctx, []string{"-addr", "127.0.0.1:0"}, &out, &errOut, func(k string) string { return env[k] }, ready)
	}()
	addr := <-ready
	_, _, resp := connect(t, addr, "example.com:443")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("CONNECT = %d, want 403", resp.StatusCode)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("run exit = %d, stderr %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"run_id":"RUN9"`) || !strings.Contains(out.String(), "egress_denied") {
		t.Errorf("log output missing run id or denial: %s", out.String())
	}
}

func TestEgress_AC3_runRejectsBadListenAddress(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), []string{"-addr", "256.0.0.1:99999"}, &out, &errOut, func(string) string { return "" }, nil); code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if code := run(context.Background(), []string{"-nope"}, &out, &errOut, func(string) string { return "" }, nil); code != 2 {
		t.Errorf("bad flag exit = %d, want 2", code)
	}
}
