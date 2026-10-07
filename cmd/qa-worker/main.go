// Command qa-worker is the pipeline worker process. It subscribes to
// com.forgeqa.run.started and com.forgeqa.run.resumed on the qa-bus, runs the
// stages S00-S11 of each run (pkg/lib/pipeline) and serves /healthz and
// /readyz plus the Dapr subscription routes on QA_HEALTH_ADDR (default :8081).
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
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rs/zerolog"
)

const (
	serviceName        = "qa-worker"
	defaultHealthAddr  = ":8081"
	defaultConcurrency = 2
	defaultLogLevel    = "info"
	probeTimeout       = 2 * time.Second
)

// version is stamped from the VERSION file at build time.
var version = "dev"

type config struct {
	HealthAddr  string
	Concurrency int
	LogLevel    string
	DatabaseURL string
}

// loadConfig reads QA_HEALTH_ADDR, QA_WORKER_CONCURRENCY, LOG_LEVEL and
// DATABASE_URL. A concurrency that is not a positive integer is an error: a
// worker that silently runs one run at a time would hide a typo.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{HealthAddr: defaultHealthAddr, Concurrency: defaultConcurrency, LogLevel: defaultLogLevel, DatabaseURL: getenv("DATABASE_URL")}
	if v := getenv("QA_HEALTH_ADDR"); v != "" {
		cfg.HealthAddr = v
	}
	if v := getenv("LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}
	if v := getenv("QA_WORKER_CONCURRENCY"); v != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 {
			return config{}, fmt.Errorf("QA_WORKER_CONCURRENCY must be a positive integer, got %q", v)
		}
		cfg.Concurrency = n
	}
	return cfg, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

func run(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(serviceName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print the version and exit")
	healthcheck := fs.Bool("healthcheck", false, "probe /healthz on QA_HEALTH_ADDR and exit 0 when it answers 200")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	cfg, err := loadConfig(getenv)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, serviceName+":", err)
		return 2
	}
	switch {
	case *showVersion:
		_, _ = fmt.Fprintln(stdout, version)
		return 0
	case *healthcheck:
		if err := probeHealth(cfg.HealthAddr); err != nil {
			_, _ = fmt.Fprintln(stderr, "healthcheck failed:", err)
			return 1
		}
		return 0
	}

	logger := newLogger(stderr, cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info().Str("service", serviceName).Str("module", "main").
		Str("version", version).Str("addr", cfg.HealthAddr).Int("concurrency", cfg.Concurrency).Msg("starting")
	if err := start(ctx, cfg, getenv, logger); err != nil {
		logger.Error().Str("service", serviceName).Str("module", "main").Err(err).Msg("worker stopped")
		return 1
	}
	logger.Info().Str("service", serviceName).Str("module", "main").Msg("worker stopped")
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
