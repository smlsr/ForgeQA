// Command qa-api serves the FORGE-QA public and console HTTP API.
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
	"strings"
	"syscall"
	"time"

	"github.com/rs/zerolog"
)

const (
	defaultHTTPAddr = ":8080"
	defaultLogLevel = "info"
	probeTimeout    = 2 * time.Second
)

// version is stamped from the VERSION file at build time (make build, Dockerfile).
var version = "dev"

type config struct {
	HTTPAddr string
	LogLevel string
}

func loadConfig(getenv func(string) string) config {
	cfg := config{HTTPAddr: defaultHTTPAddr, LogLevel: defaultLogLevel}
	if v := getenv("QA_HTTP_ADDR"); v != "" {
		cfg.HTTPAddr = v
	}
	if v := getenv("LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}
	return cfg
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

func run(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(serviceName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print the version and exit")
	healthcheck := fs.Bool("healthcheck", false, "probe /healthz on QA_HTTP_ADDR and exit 0 when it answers 200")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	cfg := loadConfig(getenv)
	switch {
	case *showVersion:
		_, _ = fmt.Fprintln(stdout, version)
		return 0
	case *healthcheck:
		if err := probeHealth(cfg.HTTPAddr); err != nil {
			_, _ = fmt.Fprintln(stderr, "healthcheck failed:", err)
			return 1
		}
		return 0
	}

	logger := newLogger(stderr, cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info().Str("service", serviceName).Str("module", "main").
		Str("version", version).Str("addr", cfg.HTTPAddr).Msg("starting")
	opts, closeOpts, err := loadRouterOptions(ctx, getenv, NewRegistry(), logger)
	if err != nil {
		logger.Error().Str("service", serviceName).Str("module", "main").Err(err).Msg("router configuration failed")
		return 1
	}
	defer closeOpts()
	if err := serve(ctx, cfg.HTTPAddr, newAPIRouter(opts)); err != nil {
		logger.Error().Str("service", serviceName).Str("module", "main").Err(err).Msg("server stopped")
		return 1
	}
	return 0
}

func newLogger(w io.Writer, level string) zerolog.Logger {
	lvl, err := zerolog.ParseLevel(strings.ToLower(level))
	if err != nil || lvl == zerolog.NoLevel {
		lvl = zerolog.InfoLevel
	}
	return zerolog.New(w).Level(lvl).With().Timestamp().Logger()
}

// probeHealth is the container HEALTHCHECK: the distroless image has no curl.
func probeHealth(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", http.NoBody)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
