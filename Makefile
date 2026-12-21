VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: test build build-arm64 sounds

test:
	go vet ./...
	go test -race -count=1 ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/boxify-agent ./cmd/boxify-agent
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/boxify-companion ./cmd/boxify-companion

build-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/boxify-agent-linux-arm64 ./cmd/boxify-agent

sounds:
	python3 tools/gensounds.py sounds
