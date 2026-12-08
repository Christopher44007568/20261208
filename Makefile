.PHONY: all test test-go test-web run vet

all: test

test: test-go test-web

test-go:
	go test ./...

test-web:
	npm test

vet:
	go vet ./...

run:
	go run ./cmd/server -addr :8080 -web ./web
