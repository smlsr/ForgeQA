// Command busprobe is a throwaway bus subscriber for the local compose stack.
//
// It stands in for qa-worker until that process exists: it subscribes to the
// types in QA_PROBE_TYPES (default com.forgeqa.run.started), keeps every event
// it receives and lists them at GET /received. The integration test in
// pkg/lib/bus publishes through a sidecar and reads this list to prove the
// whole path, envelope included, works on real Dapr and Redis Streams.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	defaultAddr = ":8081"
	defaultType = bus.TypeRunStarted
)

type store struct {
	mu     sync.Mutex
	events []bus.CloudEvent
}

func (s *store) add(_ context.Context, e bus.CloudEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, e)
	return nil
}

func (s *store) list(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	out := append([]bus.CloudEvent{}, s.events...)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// newHandler serves the subscriber routes plus /healthz and /received.
func newHandler(sub *bus.Subscriber, s *store) http.Handler {
	r := chi.NewRouter()
	r.Mount("/", sub.Routes())
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	r.Get("/received", s.list)
	return r
}

func newSubscriber(getenv func(string) string, s *store) (*bus.Subscriber, error) {
	sub := bus.NewSubscriber("busprobe", bus.NewMemoryDedupe(nil), bus.WithSubscriberComponent(bus.Component(getenv)))
	types := getenv("QA_PROBE_TYPES")
	if types == "" {
		types = defaultType
	}
	for _, t := range strings.Split(types, ",") {
		if err := sub.Handle(strings.TrimSpace(t), s.add); err != nil {
			return nil, err
		}
	}
	return sub, nil
}

func main() { os.Exit(run(os.Getenv)) }

func run(getenv func(string) string) int {
	logger := qalog.New("busprobe", "main")
	s := &store{}
	sub, err := newSubscriber(getenv, s)
	if err != nil {
		logger.Error().Err(err).Msg("busprobe misconfigured")
		return 2
	}
	addr := getenv("QA_HEALTH_ADDR")
	if addr == "" {
		addr = defaultAddr
	}
	srv := &http.Server{Addr: addr, Handler: newHandler(sub, s), ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	logger.Info().Str("addr", addr).Strs("types", sub.Types()).Msg("busprobe listening")
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error().Err(err).Msg("busprobe stopped")
		return 1
	}
	return 0
}
