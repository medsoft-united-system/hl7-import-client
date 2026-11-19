GO ?= go

.PHONY: run test test-core test-network test-keychain vet build check client-cert package

run:
	$(GO) run ./cmd/import-client

test:
	$(GO) test -race -count=1 -timeout=120s ./...

test-core:
	$(GO) test -race -count=1 ./internal/application ./internal/adapters/fake

test-network:
	$(GO) test -race -count=1 -timeout=45s -v ./internal/testsupport/fakehis ./internal/adapters/connection

test-keychain:
	HL7_TEST_NATIVE_KEYCHAIN=1 $(GO) test -count=1 -run TestNativeKeychainRoundTrip -timeout=30s ./internal/adapters/settings

vet:
	$(GO) vet ./...

build:
	mkdir -p build
	$(GO) build -o build/import-client ./cmd/import-client

check: test vet build

# Run from the project root; quoted paths with spaces are supported by the CLI.
client-cert:
	$(GO) run ./cmd/client-cert -mode csr -cn "$(CN)"

package:
	sh scripts/package-macos.sh
