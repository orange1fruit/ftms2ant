SHELL := /bin/sh

GO ?= go
GOFILES := $(shell find cmd internal -type f -name '*.go' | sort)
IMAGE ?= registry.gitlab.com/orangefruit/ftms2ant
IMAGE_TAG ?= latest
IMAGE_REF := $(IMAGE):$(IMAGE_TAG)
PLATFORM ?= linux/arm64
TOOLBIN ?= $(CURDIR)/.tools/bin
GOLANGCI_LINT ?= $(TOOLBIN)/golangci-lint
GOVULNCHECK ?= $(TOOLBIN)/govulncheck
GITLEAKS ?= $(TOOLBIN)/gitleaks
GOLANGCI_LINT_VERSION ?= v2.11.4
GOVULNCHECK_VERSION ?= v1.1.4
GITLEAKS_VERSION ?= v8.30.1
VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
BUILDINFO_PKG := github.com/orange1fruit/ftms2ant/internal/buildinfo
LDFLAGS := -X '$(BUILDINFO_PKG).version=$(VERSION)' -X '$(BUILDINFO_PKG).commit=$(COMMIT)' -X '$(BUILDINFO_PKG).date=$(BUILD_DATE)'

.PHONY: bootstrap-tools fmtcheck test lint vulncheck secretcheck verify-fast verify securitylab build build-ftms2ant build-ftmsscan build-device-plugin image-build image-push k8s-render verify-release release-artifacts clean

bootstrap-tools:
	@mkdir -p "$(TOOLBIN)"
	GOBIN="$(TOOLBIN)" $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	GOBIN="$(TOOLBIN)" $(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	GOBIN="$(TOOLBIN)" $(GO) install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)

fmtcheck:
	@out="$$(gofmt -l $(GOFILES))"; \
	if [ -n "$$out" ]; then \
		echo "gofmt found unformatted files:"; \
		echo "$$out"; \
		exit 1; \
	fi

test:
	$(GO) test ./...

lint:
	@test -x "$(GOLANGCI_LINT)" || { echo "missing $(GOLANGCI_LINT); run 'make bootstrap-tools'"; exit 1; }
	$(GOLANGCI_LINT) run

vulncheck:
	@test -x "$(GOVULNCHECK)" || { echo "missing $(GOVULNCHECK); run 'make bootstrap-tools'"; exit 1; }
	$(GOVULNCHECK) ./...

secretcheck:
	@test -x "$(GITLEAKS)" || { echo "missing $(GITLEAKS); run 'make bootstrap-tools'"; exit 1; }
	$(GITLEAKS) dir --config .gitleaks.toml .

verify-fast: fmtcheck
	$(GO) vet ./...
	$(MAKE) test

verify: verify-fast lint vulncheck

securitylab:
	uv run --script scripts/security/run_security_lab.py

build: build-ftms2ant build-ftmsscan build-device-plugin

build-ftms2ant:
	@mkdir -p dist
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/ftms2ant ./cmd/ftms2ant

build-ftmsscan:
	@mkdir -p dist
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/ftmsscan ./cmd/ftmsscan

build-device-plugin:
	@mkdir -p dist
	$(GO) build -trimpath -o dist/ftms2ant-device-plugin ./cmd/ftms2ant-device-plugin

image-build:
	docker build --platform "$(PLATFORM)" \
		--build-arg VERSION="$(VERSION)" \
		--build-arg COMMIT="$(COMMIT)" \
		--build-arg BUILD_DATE="$(BUILD_DATE)" \
		-t "$(IMAGE_REF)" .

image-push:
	docker push "$(IMAGE_REF)"

k8s-render:
	kubectl kustomize k8s/overlays/rpi5

verify-release: verify secretcheck
	$(GO) test -race ./...
	$(MAKE) release-artifacts VERSION=$(VERSION) COMMIT=$(COMMIT) BUILD_DATE=$(BUILD_DATE)

release-artifacts:
	@mkdir -p dist
	GOOS=darwin GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/ftms2ant-darwin-arm64 ./cmd/ftms2ant
	GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/ftms2ant-linux-arm64 ./cmd/ftms2ant
	GOOS=linux GOARCH=arm64 $(GO) build -trimpath -o dist/ftms2ant-device-plugin-linux-arm64 ./cmd/ftms2ant-device-plugin

clean:
	rm -rf dist
