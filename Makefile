.PHONY: run test go-test web-test build

run:
	go run ./cmd/hieragg -addr :8080 -static web

build:
	go build ./...

test: go-test web-test

go-test:
	go test ./...

web-test:
	node --test 'web/**/*.test.mjs' web/app.domtest.mjs
