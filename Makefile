.PHONY: run test simulate

run:
	go run .

test:
	go test ./...

simulate:
	go run ./cmd/reltime-sim -out artifacts/sim-output.json
