.PHONY: cli web build

cli:
	go run ./cmd/cli

web:
	go run ./cmd/web

build:
	go build -trimpath -o bin/cli ./cmd/cli
	go build -trimpath -o bin/web ./cmd/web
