.PHONY: run demo test lint build cover

run:
	go run ./cmd/fxd

# Offline demo with real TCMB history for USD/EUR/GBP (Jul–Nov 2026).
demo:
	FXD_NOW=2026-11-29 go run ./cmd/fxd -source csv:testdata/history.csv -data /tmp/fxd-demo -days 140

test:
	go test -race -count=1 ./...

cover:
	go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

lint:
	test -z "$$(gofmt -l .)" && go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/fxd ./cmd/fxd
