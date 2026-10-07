// Command qa-egress is the egress proxy sidecar of a docker sandbox. It is a
// small HTTP CONNECT proxy that lets a sandbox reach only the hosts in
// QA_SANDBOX_EGRESS_ALLOW (exact names or `*.suffix`) and logs every denied host.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	defaultAddr     = ":3128"
	shutdownTimeout = 5 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.Getenv, nil))
}

// run serves until ctx ends. ready, when not nil, receives the bound address.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string, ready chan<- string) int {
	fs := flag.NewFlagSet("qa-egress", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", envOr(getenv, "QA_EGRESS_ADDR", defaultAddr), "listen address")
	allowCSV := fs.String("allow", getenv("QA_SANDBOX_EGRESS_ALLOW"), "comma-separated allowed hosts")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	runID := getenv("QA_RUN_ID")
	logger := log.New("qa-egress", "proxy", log.WithOutput(stdout)).With().Str("run_id", runID).Logger()
	allow := parseAllowList(*allowCSV)
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "qa-egress: listen:", err)
		return 1
	}
	return serve(ctx, ln, newProxy(allow, logger), logger, allow, ready)
}

func serve(ctx context.Context, ln net.Listener, p *proxy, logger zerolog.Logger, allow allowList, ready chan<- string) int {
	srv := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	hosts := describeAllow(allow)
	sort.Strings(hosts)
	logger.Info().Str("addr", ln.Addr().String()).Strs("allow", hosts).Msg("egress_listening")
	if ready != nil {
		ready <- ln.Addr().String()
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error().Err(err).Msg("egress_serve_failed")
			return 1
		}
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}
	return 0
}

func envOr(getenv func(string) string, key, def string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return def
}
