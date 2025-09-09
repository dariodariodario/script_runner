BINARY := scriptrunner
IMAGE ?= scriptrunner
VERSION ?= latest
BINS_DIR := bin
DOCKER_BUILD := docker buildx build

.PHONY: build test run clean

build:
	GOOS=$(shell go env GOOS) GOARCH=$(shell go env GOARCH) CGO_ENABLED=0 go build -ldflags "-s -w" -o $(BINS_DIR)/$(BINARY) ./cmd/scriptrunner

build-mac:
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags "-s -w" -o $(BINS_DIR)/$(BINARY)-darwin-amd64 ./cmd/scriptrunner
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w" -o $(BINS_DIR)/$(BINARY)-darwin-arm64 ./cmd/scriptrunner

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o $(BINS_DIR)/$(BINARY)-linux-amd64 ./cmd/scriptrunner
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "-s -w" -o $(BINS_DIR)/$(BINARY)-linux-arm64 ./cmd/scriptrunner

# Build common OS/arch combos (adds .exe on Windows)
.PHONY: build-all
build-all:
	@mkdir -p $(BINS_DIR)
	@set -e; \
	for os in linux darwin windows; do \
	  for arch in amd64 arm64; do \
	    out=$(BINS_DIR)/$(BINARY)-$$os-$$arch; \
	    ext=""; if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
	    echo "Building $$out$$ext"; \
	    CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -ldflags "-s -w" -o $$out$$ext ./cmd/scriptrunner; \
	  done; \
	done

test:
	go test ./...

run:
	go run ./cmd/scriptrunner -config config.conf

clean:
	rm -rf bin

# Docker images per architecture (linux only)
.PHONY: docker-build-linux-amd64 docker-build-linux-arm64 docker-build-all
docker-build-linux-amd64:
	$(DOCKER_BUILD) --platform linux/amd64 -t $(IMAGE):$(VERSION)-amd64 --load .

docker-build-linux-arm64:
	$(DOCKER_BUILD) --platform linux/arm64 -t $(IMAGE):$(VERSION)-arm64 --load .

docker-build-all: docker-build-linux-amd64 docker-build-linux-arm64
