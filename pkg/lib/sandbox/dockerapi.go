package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// This file is a small client for the Docker Engine HTTP API: exactly the
// calls the sandbox needs. It speaks to the unix socket (or a tcp:// host)
// with net/http, and hijacks the connection for exec streams.

const apiVersion = "v1.43"

type dockerClient struct {
	network, addr string
	http          *http.Client
}

// apiError is an error the engine answered with.
type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string { return fmt.Sprintf("docker api: %d: %s", e.Status, e.Message) }

func isNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

func newDockerClient(host string) (*dockerClient, error) {
	if host == "" {
		host = os.Getenv("DOCKER_HOST")
	}
	if host == "" {
		host = "unix:///var/run/docker.sock"
	}
	u, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("sandbox: docker host %q: %w", host, err)
	}
	c := &dockerClient{}
	switch u.Scheme {
	case "unix":
		c.network, c.addr = "unix", u.Path
	case "tcp", "http":
		c.network, c.addr = "tcp", u.Host
	default:
		return nil, fmt.Errorf("sandbox: docker host %q: scheme %q is not supported (unix or tcp)", host, u.Scheme)
	}
	c.http = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, c.network, c.addr)
		},
		DisableKeepAlives: true,
	}}
	return c, nil
}

func (c *dockerClient) url(p string, q url.Values) string {
	u := "http://docker/" + apiVersion + p
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}

// do sends one JSON request and decodes a JSON answer into out (when not nil).
func (c *dockerClient) do(ctx context.Context, method, p string, q url.Values, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url(p, q), rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("docker api %s %s: %w", method, p, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotModified {
		var m struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &m)
		if m.Message == "" {
			m.Message = strings.TrimSpace(string(data))
		}
		return &apiError{Status: resp.StatusCode, Message: m.Message}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *dockerClient) ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/_ping", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("docker is not reachable at %s: %w", c.addr, err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("docker ping: status %d", resp.StatusCode)
	}
	return nil
}

func (c *dockerClient) imageExists(ctx context.Context, ref string) (bool, error) {
	err := c.do(ctx, http.MethodGet, "/images/"+url.PathEscape(ref)+"/json", nil, nil, nil)
	if isNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

// pullImage pulls ref and reads the progress stream to its end, so an error in
// the stream (which comes with status 200) is not lost.
func (c *dockerClient) pullImage(ctx context.Context, ref string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url("/images/create", url.Values{"fromImage": {ref}}), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("docker pull %s: %w", ref, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("docker pull %s: %d: %s", ref, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	dec := json.NewDecoder(resp.Body)
	for {
		var m struct {
			Error string `json:"error"`
		}
		if err := dec.Decode(&m); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("docker pull %s: %w", ref, err)
		}
		if m.Error != "" {
			return fmt.Errorf("docker pull %s: %s", ref, m.Error)
		}
	}
}

type createdID struct {
	ID string `json:"Id"`
}

func (c *dockerClient) createNetwork(ctx context.Context, name string, labels map[string]string) (string, error) {
	var out createdID
	err := c.do(ctx, http.MethodPost, "/networks/create", nil, map[string]any{
		"Name": name, "Driver": "bridge", "Internal": true, "Labels": labels,
	}, &out)
	return out.ID, err
}

func (c *dockerClient) connectNetwork(ctx context.Context, network, container string, aliases []string) error {
	body := map[string]any{"Container": container}
	if len(aliases) > 0 {
		body["EndpointConfig"] = map[string]any{"Aliases": aliases}
	}
	return c.do(ctx, http.MethodPost, "/networks/"+url.PathEscape(network)+"/connect", nil, body, nil)
}

func (c *dockerClient) removeNetwork(ctx context.Context, id string) error {
	err := c.do(ctx, http.MethodDelete, "/networks/"+url.PathEscape(id), nil, nil, nil)
	if isNotFound(err) {
		return nil
	}
	return err
}

func (c *dockerClient) createContainer(ctx context.Context, name string, cfg map[string]any) (string, error) {
	var out createdID
	err := c.do(ctx, http.MethodPost, "/containers/create", url.Values{"name": {name}}, cfg, &out)
	return out.ID, err
}

func (c *dockerClient) startContainer(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/containers/"+id+"/start", nil, nil, nil)
}

func (c *dockerClient) removeContainer(ctx context.Context, id string) error {
	err := c.do(ctx, http.MethodDelete, "/containers/"+id, url.Values{"force": {"1"}, "v": {"1"}}, nil, nil)
	if isNotFound(err) {
		return nil
	}
	return err
}

// containerLogs returns the demultiplexed stdout and stderr of a container.
func (c *dockerClient) containerLogs(ctx context.Context, id string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url("/containers/"+id+"/logs", url.Values{"stdout": {"1"}, "stderr": {"1"}}), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return "", &apiError{Status: resp.StatusCode, Message: "logs"}
	}
	var buf bytes.Buffer
	if err := demux(resp.Body, &buf, &buf); err != nil && !errors.Is(err, io.EOF) {
		return buf.String(), err
	}
	return buf.String(), nil
}

// listContainers returns the ids of every container (running or not) that
// carries the label.
func (c *dockerClient) listContainers(ctx context.Context, label string) ([]string, error) {
	filters, _ := json.Marshal(map[string][]string{"label": {label}})
	var out []struct {
		ID string `json:"Id"`
	}
	if err := c.do(ctx, http.MethodGet, "/containers/json", url.Values{"all": {"1"}, "filters": {string(filters)}}, nil, &out); err != nil {
		return nil, err
	}
	ids := make([]string, len(out))
	for i, o := range out {
		ids[i] = o.ID
	}
	return ids, nil
}

type execConfig struct {
	Argv  []string
	Env   []string
	Dir   string
	Stdin []byte
}

// exec runs a command in a running container and returns its exit code and
// capped output. When ctx ends the connection is dropped; the caller must
// then kill the container, because the engine cannot signal an exec.
func (c *dockerClient) exec(ctx context.Context, container string, cfg execConfig, maxOut int) (rawResult, error) {
	var created createdID
	body := map[string]any{
		"AttachStdin": len(cfg.Stdin) > 0, "AttachStdout": true, "AttachStderr": true,
		"Cmd": cfg.Argv, "Env": cfg.Env,
	}
	if cfg.Dir != "" {
		body["WorkingDir"] = cfg.Dir
	}
	if err := c.do(ctx, http.MethodPost, "/containers/"+container+"/exec", nil, body, &created); err != nil {
		return rawResult{}, err
	}
	conn, br, err := c.hijack(ctx, "/exec/"+created.ID+"/start", map[string]any{"Detach": false, "Tty": false})
	if err != nil {
		return rawResult{}, err
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	if len(cfg.Stdin) > 0 {
		go func() {
			_, _ = conn.Write(cfg.Stdin)
			if cw, ok := conn.(interface{ CloseWrite() error }); ok {
				_ = cw.CloseWrite()
			}
		}()
	}
	stdout, stderr := &limitBuffer{max: maxOut}, &limitBuffer{max: maxOut}
	derr := demux(br, stdout, stderr)
	res := rawResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	if derr != nil && !errors.Is(derr, io.EOF) {
		return res, derr
	}
	code, err := c.execExitCode(ctx, created.ID)
	res.ExitCode = code
	return res, err
}

func (c *dockerClient) execExitCode(ctx context.Context, id string) (int, error) {
	deadline := time.Now().Add(5 * time.Second)
	for {
		var st struct {
			Running  bool `json:"Running"`
			ExitCode int  `json:"ExitCode"`
		}
		if err := c.do(ctx, http.MethodGet, "/exec/"+id+"/json", nil, nil, &st); err != nil {
			return -1, err
		}
		if !st.Running {
			return st.ExitCode, nil
		}
		if time.Now().After(deadline) {
			return -1, fmt.Errorf("docker exec %s still running after its stream closed", id)
		}
		select {
		case <-ctx.Done():
			return -1, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// hijack POSTs body to p and upgrades the connection to a raw stream.
func (c *dockerClient) hijack(ctx context.Context, p string, body any) (net.Conn, *bufio.Reader, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, nil, err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, c.network, c.addr)
	if err != nil {
		return nil, nil, fmt.Errorf("docker api: %w", err)
	}
	req := fmt.Sprintf("POST /%s%s HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: %d\r\n\r\n", apiVersion, p, len(payload))
	if _, err := io.WriteString(conn, req); err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	if _, err := conn.Write(payload); err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
	if err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("docker api: %w", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = conn.Close()
		return nil, nil, &apiError{Status: resp.StatusCode, Message: strings.TrimSpace(string(b))}
	}
	return conn, br, nil
}

// demux reads Docker's multiplexed stream: 8-byte frames of
// [stream, 0, 0, 0, size big-endian] followed by size bytes.
func demux(r io.Reader, stdout, stderr io.Writer) error {
	var hdr [8]byte
	for {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return io.EOF
			}
			return err
		}
		n := int64(binary.BigEndian.Uint32(hdr[4:]))
		var w io.Writer = io.Discard
		switch hdr[0] {
		case 1:
			w = stdout
		case 2:
			w = stderr
		}
		if _, err := io.CopyN(w, r, n); err != nil {
			if errors.Is(err, io.EOF) {
				return io.EOF
			}
			return err
		}
	}
}
