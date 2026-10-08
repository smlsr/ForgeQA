package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

const dialTimeout = 10 * time.Second

// proxy is an HTTP proxy that tunnels CONNECT and forwards plain HTTP only to
// hosts on its allow-list. Everything else gets 403 and a warn line naming the
// denied host and the run.
type proxy struct {
	allow  allowList
	logger zerolog.Logger
	dial   func(ctx context.Context, network, addr string) (net.Conn, error)
	rt     http.RoundTripper
}

func newProxy(allow allowList, logger zerolog.Logger) *proxy {
	d := &net.Dialer{Timeout: dialTimeout}
	return &proxy{
		allow:  allow,
		logger: logger,
		dial:   d.DialContext,
		rt: &http.Transport{
			Proxy:               nil,
			DialContext:         d.DialContext,
			TLSHandshakeTimeout: dialTimeout,
		},
	}
}

func (p *proxy) deny(w http.ResponseWriter, method, host string) {
	p.logger.Warn().Str("host", hostOnly(host)).Str("method", method).Msg("egress_denied")
	http.Error(w, "egress to this host is not allowed", http.StatusForbidden)
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodConnect:
		p.connect(w, r)
	case r.URL.IsAbs() && r.URL.Host != "":
		p.forward(w, r)
	case r.URL.Path == "/healthz":
		w.WriteHeader(http.StatusOK)
	default:
		http.Error(w, "this is a proxy: send a CONNECT or an absolute-URI request", http.StatusBadRequest)
	}
}

func (p *proxy) connect(w http.ResponseWriter, r *http.Request) {
	if !p.allow.allows(r.Host) {
		p.deny(w, r.Method, r.Host)
		return
	}
	upstream, err := p.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		p.logger.Warn().Str("host", hostOnly(r.Host)).Err(err).Msg("egress_dial_failed")
		http.Error(w, "upstream unreachable", http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = upstream.Close()
		http.Error(w, "hijacking is not supported", http.StatusInternalServerError)
		return
	}
	client, buf, err := hj.Hijack()
	if err != nil {
		_ = upstream.Close()
		return
	}
	_, _ = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n")
	p.logger.Debug().Str("host", hostOnly(r.Host)).Msg("egress_tunnel")
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if n := buf.Reader.Buffered(); n > 0 {
			b, _ := buf.Reader.Peek(n)
			_, _ = upstream.Write(b)
		}
		_, _ = io.Copy(upstream, client)
		closeWrite(upstream)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(client, upstream)
		closeWrite(client)
	}()
	wg.Wait()
	_ = client.Close()
	_ = upstream.Close()
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

var hopHeaders = []string{"Connection", "Proxy-Connection", "Proxy-Authenticate", "Proxy-Authorization", "Keep-Alive", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

func (p *proxy) forward(w http.ResponseWriter, r *http.Request) {
	if !p.allow.allows(r.URL.Host) {
		p.deny(w, r.Method, r.URL.Host)
		return
	}
	out := r.Clone(r.Context())
	out.RequestURI = ""
	for _, h := range hopHeaders {
		out.Header.Del(h)
	}
	resp, err := p.rt.RoundTrip(out)
	if err != nil {
		p.logger.Warn().Str("host", hostOnly(r.URL.Host)).Err(err).Msg("egress_forward_failed")
		http.Error(w, "upstream unreachable", http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	for _, h := range hopHeaders {
		resp.Header.Del(h)
	}
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// describeAllow renders the list for the startup log line.
func describeAllow(a allowList) []string {
	out := make([]string, 0, len(a.exact)+len(a.suffix))
	for h := range a.exact {
		out = append(out, h)
	}
	for _, s := range a.suffix {
		out = append(out, "*"+strings.TrimSpace(s))
	}
	return out
}
