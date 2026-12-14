GOBIN_DIR := $(shell go env GOPATH)/bin
export PATH := $(GOBIN_DIR):$(PATH)

# VDS₁ — proxy (WebSocket + gRPC-клиент), VDS₂ — agent (gRPC-сервер)
VDS1 := root@185.104.251.226
VDS2 := root@185.102.139.161

.PHONY: proto fmt fix build deploy

proto:
	protoc --go_out=. --go_opt=paths=source_relative \
	       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
	       proto/rexec.proto

fmt:
	golangci-lint fmt

fix: fmt
	golangci-lint run --fix ./...

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/agent ./cmd/agent
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/proxy ./cmd/proxy

deploy: build
	ssh $(VDS2) 'tmux kill-session -t lab15 2>/dev/null; mkdir -p lab15'
	scp bin/agent $(VDS2):lab15/
	ssh $(VDS2) 'tmux new -d -s lab15 "cd lab15 && ./agent; read"'
	ssh $(VDS1) 'tmux kill-session -t lab15 2>/dev/null; mkdir -p lab15'
	scp bin/proxy $(VDS1):lab15/
	ssh $(VDS1) 'tmux new -d -s lab15 "cd lab15 && ./proxy; read"'
