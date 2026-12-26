#!/bin/sh
# Helper for machines without Go installed: run Go commands inside the golang Docker image.
# Usage (from the repo root):
#   docker run --rm -v "$PWD/backend:/src" -w /src golang:1.25 sh scripts/docker-go.sh check
set -e
case "$1" in
  check)
    test -z "$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
    go vet ./...
    go test ./...
    ;;
  pin)
    for v in 0.58.0 0.55.0 0.52.0 0.50.0 0.48.0 0.45.0 0.43.0; do
      if go get "golang.org/x/crypto@v$v" >/dev/null 2>&1; then echo "using x/crypto v$v"; break; fi
    done
    go mod tidy
    ;;
  *)
    exec "$@"
    ;;
esac
