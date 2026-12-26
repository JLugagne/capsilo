.PHONY: build build-web test test-short test-e2e-ui test-e2e-docker lint arch-lint fmt release-images

BINARY := capsilo

build-web:
	cd web && npm ci && npm run build

build:
	go build -o bin/$(BINARY) .

test-short:
	go test -race -short -count=1 ./...

test:
	go test -race -count=1 ./...

test-e2e-ui:
	npm --prefix tests/e2e-playwright test

# Run Playwright E2E suite inside the official Playwright Docker image.
# Usage: make test-e2e-docker [ARGS="--security-only"]
test-e2e-docker:
	bash scripts/run-playwright-docker.sh $(ARGS)

arch-lint:
	go-arch-lint check

lint:
	go vet ./...
	golangci-lint run ./...
	go-arch-lint check

fmt:
	find . -type f -name '*.go' -not -path './vendor/*' -exec goimports -w {} \;

# Local replacement for the GHCR publish job when Actions minutes are unavailable.
# Usage: make release-images TAG=v0.21.0 [ARGS="--dry-run --latest"]
release-images:
	bash scripts/push-images-on-tag.sh $(ARGS) $(TAG)
