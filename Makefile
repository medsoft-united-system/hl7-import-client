GO ?= go

.PHONY: run test test-core test-network vet build check

run:
	$(GO) run ./cmd/import-client

test:
	$(GO) test -race -count=1 -timeout=120s ./...

test-core:
	$(GO) test -race -count=1 ./internal/application ./internal/adapters/fake

test-network:
	$(GO) test -race -count=1 -timeout=45s -v ./internal/testsupport/fakehis

vet:
	$(GO) vet ./...

build:
	mkdir -p build
	$(GO) build -o build/import-client ./cmd/import-client

check: test vet build
