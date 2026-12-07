GO ?= go
ADDR ?= :8080

.PHONY: build test race run smoke ui clean

build:
	$(GO) build -o hiertable ./cmd/server

test:
	$(GO) test ./... -count=1

race:
	$(GO) test ./... -race -count=1

run: build
	./hiertable --addr $(ADDR) --web web

smoke:
	python3 scripts/smoke.py http://localhost$(ADDR)

ui:
	PLAYWRIGHT_BROWSERS_PATH=$${PLAYWRIGHT_BROWSERS_PATH:-$$HOME/.cache/ms-playwright} \
	node scripts/ui-test.mjs

clean:
	rm -f hiertable
