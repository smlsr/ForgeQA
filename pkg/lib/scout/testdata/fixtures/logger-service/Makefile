.PHONY: build run test

build:
	go build -o bin/logger ./cmd/consumer

run: build
	./bin/logger

test:
	go test ./test/...
