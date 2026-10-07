package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

const (
	sweepInterval = time.Hour
	daprHTTPPort  = "3500"
)

// parts is everything the worker is made of. start fills it from the
// environment; tests fill it with fakes.
type parts struct {
	Deps        ports.Deps
	Store       pipeline.Store
	Items       workqueue.Store
	Publisher   bus.Publisher
	Dedupe      bus.DedupeStore
	Component   string
	Concurrency int
	Registry    *pipeline.Registry
	Ready       map[string]checkFunc
	Logger      zerolog.Logger
}

// worker is the assembled process: a runner subscribed to the bus and the HTTP
// handler that serves health and the Dapr subscription routes.
type worker struct {
	Runner     *pipeline.Runner
	Subscriber *bus.Subscriber
	Handler    http.Handler
}

// assemble wires the runner to the bus. serve makes the context of every
// delivery a child of the process context, so a stopping worker finishes the
// stage it is in, answers RETRY for the delivery and starts no further stage.
func assemble(p parts) (*worker, error) {
	runner, err := pipeline.NewRunner(pipeline.Options{
		Deps: p.Deps, Store: p.Store, Queue: workqueue.New(p.Items, nil), Events: p.Publisher,
		Registry: p.Registry, Config: pipeline.Config{Concurrency: p.Concurrency}, Logger: p.Logger,
	})
	if err != nil {
		return nil, err
	}
	sub := bus.NewSubscriber(serviceName, p.Dedupe, bus.WithSubscriberComponent(p.Component), bus.WithSubscriberLogger(p.Logger))
	for eventType, h := range runner.Handlers() {
		if err := sub.Handle(eventType, h); err != nil {
			return nil, err
		}
	}
	ready := newReadiness()
	for _, name := range []string{"db", "bus"} {
		check, ok := p.Ready[name]
		if !ok {
			continue
		}
		if err := ready.register(name, check); err != nil {
			return nil, err
		}
	}
	return &worker{Runner: runner, Subscriber: sub, Handler: newRouter(ready, sub.Routes(), p.Logger)}, nil
}

// start builds the real worker from the environment and serves it until ctx ends.
func start(ctx context.Context, cfg config, getenv func(string) string, logger zerolog.Logger) error {
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	deps, err := buildDeps(ctx, getenv, logger)
	if err != nil {
		return err
	}
	shutdownOtel, err := otel.Init(ctx, serviceName)
	if err != nil {
		logger.Warn().Str("service", serviceName).Str("module", "otel").Err(err).Msg("telemetry not started")
	} else {
		defer func() { _ = shutdownOtel(context.WithoutCancel(ctx)) }()
	}
	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()

	sqlDB, err := database.Gorm().DB()
	if err != nil {
		return err
	}
	component := bus.Component(getenv)
	daprPort := getenv("DAPR_HTTP_PORT")
	if daprPort == "" {
		daprPort = daprHTTPPort
	}
	w, err := assemble(parts{
		Deps:        deps,
		Store:       pipeline.NewGormStore(database),
		Items:       workqueue.NewGormStore(database),
		Publisher:   bus.NewDaprPublisher(serviceName, bus.WithComponent(component), bus.WithPublisherLogger(logger)),
		Dedupe:      bus.NewSQLDedupe(sqlDB, nil),
		Component:   component,
		Concurrency: cfg.Concurrency,
		Registry:    pipeline.Default,
		Ready: map[string]checkFunc{
			"db":  database.Ping,
			"bus": daprHealthCheck(&http.Client{Timeout: checkBudget}, daprPort),
		},
		Logger: logger,
	})
	if err != nil {
		return err
	}
	go w.Subscriber.RunSweeper(ctx, sweepInterval)
	return serve(ctx, cfg.HealthAddr, w.Handler)
}
