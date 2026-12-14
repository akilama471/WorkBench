# WorkBench — thin Makefile wrapper around `go run ./scripts`.
#
# The real, cross-platform build logic lives in scripts/ so it works identically
# on Windows, macOS and Linux without installing GNU Make. Use the Makefile only
# if you happen to have `make`; otherwise call the Go tool directly:
#
#   go run ./scripts build
#   go run ./scripts test
#
# Usage:
#   make build
#   make build VERSION=0.1.0-beta.1
#   make test / vet / fmt / clean / version

VERSION ?=

.PHONY: all build test vet fmt clean version

all: build

build:
	go run ./scripts build $(if $(VERSION),-version "$(VERSION)")

test:
	go run ./scripts test

vet:
	go run ./scripts vet

fmt:
	go run ./scripts fmt

clean:
	go run ./scripts clean

version:
	go run ./scripts version $(if $(VERSION),-version "$(VERSION)")
