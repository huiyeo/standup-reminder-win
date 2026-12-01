#!/usr/bin/env bash
set -euo pipefail

# Single source of truth for static checks, unit tests, and cross-platform builds.
# Invoked by .githooks/pre-commit, .github/workflows/ci.yml, and .github/workflows/release.yml.

MODE="${1:-full}"
CROSS_PLATFORM_PKGS=(
  ./internal/config/...
  ./internal/engine/...
  ./internal/logging/...
)

echo "[verify] Checking gofmt formatting..."
if [ "$MODE" = "--staged" ]; then
  unformatted=$(git diff --cached --name-only --diff-filter=ACM -z -- '*.go' | xargs -0 -r gofmt -l)
else
  unformatted=$(gofmt -l .)
fi
if [ -n "$unformatted" ]; then
  echo "[verify] ERROR: Unformatted Go files:"
  echo "$unformatted"
  echo "Run 'gofmt -w .' to fix."
  exit 1
fi

echo "[verify] Verifying Go module integrity..."
go mod verify

echo "[verify] Running go vet (cross-platform packages)..."
go vet "${CROSS_PLATFORM_PKGS[@]}"

echo "[verify] Running go vet (Windows amd64 & arm64)..."
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=arm64 go vet ./...

echo "[verify] Running unit tests..."
if [ "$MODE" = "--staged" ]; then
  go test "${CROSS_PLATFORM_PKGS[@]}"
else
  go test -race -v "${CROSS_PLATFORM_PKGS[@]}"
fi

echo "[verify] Verifying builds (host + Windows amd64 & arm64)..."
go build ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c -o /dev/null ./internal/platform

echo "[verify] All checks passed."
