.PHONY: build run test seed lint

build:
	go build -o bin/orders ./cmd/api

run: build
	docker compose up -d --wait
	./bin/orders

test:
	go test ./test/...

seed:
	psql "$$DATABASE_URL" -f db/seed.sql

lint:
	go vet ./...
