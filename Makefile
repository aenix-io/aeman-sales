BINARY := aeman-sales
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build frontend backend lint test test-web fmt tidy run clean

all: build

## build: build the UI then the single self-contained binary
build: frontend backend

## frontend: build the UI into web/dist (embedded into the Go binary)
frontend:
	cd web && npm ci && npm run build

## backend: build only the Go binary (expects web/dist to exist)
backend:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/aeman-sales

## lint: run golangci-lint (CI pins v2.13.2, .golangci.yaml)
lint:
	golangci-lint run

## test: run the Go tests
test:
	go test -race ./...

## test-web: typecheck and run the UI tests
test-web:
	cd web && npm run typecheck && TZ=UTC npx vitest run

## fmt: format Go code
fmt:
	golangci-lint fmt

## tidy: tidy go modules
tidy:
	go mod tidy

## run: a local demo without aeman (needs AEMAN_SALES_REPO; the UI built once)
run:
	go run ./cmd/aeman-sales serve --dev-login $${USER}

## clean: remove build artifacts
clean:
	rm -f $(BINARY)
	rm -rf web/dist/assets web/dist/index.html
