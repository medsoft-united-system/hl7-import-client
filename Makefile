GO ?= go

.PHONY: run test test-core vet build check

run:
	$(GO) run ./cmd/import-client

test:
	$(GO) test -race -count=1 ./...

test-core:
	$(GO) test -race -count=1 ./internal/application ./internal/adapters/fake

vet:
	$(GO) vet ./...

build:
	mkdir -p build
	$(GO) build -o build/import-client ./cmd/import-client

check: test vet build
