.PHONY: run test go-test web-test fmt vet

run:
	go run ./cmd/server -addr 127.0.0.1:8080

test: go-test web-test

go-test:
	go test ./...

web-test:
	node --test 'internal/server/web/js/*.test.js'

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal
