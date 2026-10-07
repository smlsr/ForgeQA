// Command go-service is a tiny order service: a chi HTTP API, a Redis stream consumer and a
// Postgres table. FIXTURE_BUG=1 drops the tax from every total.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var store Store = newMemStore()
	if url := os.Getenv("DATABASE_URL"); url != "" {
		pg, err := newPGStore(ctx, url)
		if err != nil {
			log.Fatalf("postgres: %v", err)
		}
		store = pg
	}
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		stream, err := newRedisStream(addr, "orders", "go-service", "c1")
		if err != nil {
			log.Fatalf("redis: %v", err)
		}
		go func() {
			if err := Consume(ctx, stream, &Service{Store: store}); err != nil {
				log.Printf("consumer stopped: %v", err)
			}
		}()
	}

	srv := &http.Server{Addr: env("HTTP_ADDR", ":8085"), Handler: router(store)}
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()
	log.Printf("go-service listening on %s", srv.Addr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
