# Build and maintenance tasks for html2epub. Requires GNU Make 4 and Go.

BINARY  := html2epub
CMD     := ./cmd/html2epub
DIST    := dist
VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)

STATICCHECK := honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0

PLATFORMS    := windows-amd64 windows-arm64 linux-amd64 linux-arm64 darwin-amd64 darwin-arm64
DIST_TARGETS := $(addprefix dist-,$(PLATFORMS))

ifeq ($(OS),Windows_NT)
SHELL := cmd.exe
remove_file = @if exist $(1) del /q $(1)
remove_dir  = @if exist $(1) rmdir /s /q $(1)
else
remove_file = @rm -f $(1)
remove_dir  = @rm -rf $(1)
endif

BIN := $(BINARY)$(shell go env GOEXE)

define HELP
Usage: make <target> [VERSION=v1.0.0]

Build and run
  build       Build $(BIN)
  run         Run from source, e.g. make run ARGS="page.html -o book.epub"
  install     Install html2epub in the Go bin directory
  dist        Cross-compile into $(DIST)/ for: $(PLATFORMS)
  dist-<os>-<arch>  Cross-compile for a single platform

Quality
  test        Run the tests
  test-race   Run the tests with the race detector (needs a C compiler)
  cover       Run the tests and write coverage.out and coverage.html
  fmt         Format the code
  fmt-check   Fail if the code is not formatted
  vet         Run go vet
  lint        Run staticcheck
  vuln        Scan for known vulnerabilities
  check       fmt-check, vet, lint and test
  all         check and build

Dependencies and cleanup
  deps        Download and verify the modules
  tidy        Tidy go.mod and go.sum
  clean       Remove build and coverage files
endef

.DEFAULT_GOAL := help
.PHONY: help all build run install dist test test-race cover fmt fmt-check vet lint vuln check deps tidy clean

help:
	$(info $(HELP))
	@cd .

all: check build

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) $(CMD)

run:
	go run -ldflags "$(LDFLAGS)" $(CMD) $(ARGS)

install:
	go install -trimpath -ldflags "$(LDFLAGS)" $(CMD)

dist: $(DIST_TARGETS)

dist-%: export GOOS = $(word 1,$(subst -, ,$*))
dist-%: export GOARCH = $(word 2,$(subst -, ,$*))
dist-%: export CGO_ENABLED = 0

$(DIST_TARGETS): dist-%:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/$(BINARY)-$*$(if $(filter windows-%,$*),.exe) $(CMD)

test:
	go test ./...

test-race: export CGO_ENABLED = 1
test-race:
	go test -race ./...

cover:
	go test -coverpkg=./... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
	go tool cover -html=coverage.out -o coverage.html

fmt:
	gofmt -w .

fmt-check:
	gofmt -d .

vet:
	go vet ./...

lint:
	go run $(STATICCHECK) ./...

vuln:
	go run $(GOVULNCHECK) ./...

check: fmt-check vet lint test

deps:
	go mod download
	go mod verify

tidy:
	go mod tidy

clean:
	$(call remove_file,$(BINARY))
	$(call remove_file,$(BINARY).exe)
	$(call remove_file,coverage.out)
	$(call remove_file,coverage.html)
	$(call remove_dir,$(DIST))
