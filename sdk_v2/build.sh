#!/bin/sh
# Static Linux binaries into dist/ (no libssl or other libraries needed on the server).
set -e
cd "$(dirname "$0")"
V=${VERSION:-2.0.0-$(date +%Y%m%d)}
mkdir -p dist
F="-s -w -X main.version=$V"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$F -X samsdk/internal/admin.Version=$V" -o dist/billing ./cmd/billing
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/billingctl ./cmd/billingctl
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$F" -o dist/logd ./cmd/logd
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$F" -o dist/hestia ./cmd/hestia
ls -lh dist/
