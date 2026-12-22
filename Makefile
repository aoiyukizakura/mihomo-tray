GO ?= go
OUTPUT ?= mihomo-tray.exe

.PHONY: build release version test check vet fmt

# Local injected build: uses Git metadata and permits a -dirty suffix.
build:
	$(GO) run ./tools/build -output "$(OUTPUT)"

# Release-gated build: requires a complete, clean work tree.
release:
	$(GO) run ./tools/build -release -output "$(OUTPUT)"

version:
	$(GO) run ./tools/versiongen

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -l .

check: vet test build
