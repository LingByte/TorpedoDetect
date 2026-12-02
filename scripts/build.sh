#!/usr/bin/env bash
# Build frontend then produce a single TorpedoDetect binary with embedded SPA.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "==> building web/"
(
  cd web
  if command -v bun >/dev/null 2>&1; then
    bun install --frozen-lockfile 2>/dev/null || bun install
    bun run build
  else
    npm ci 2>/dev/null || npm install
    npm run build
  fi
)

VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
BUILD_TIME="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
GIT_COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
LDFLAGS="-X main.Version=${VERSION} -X main.BuildTime=${BUILD_TIME} -X main.GitCommit=${GIT_COMMIT}"

mkdir -p bin
echo "==> building bin/TorpedoDetect"
go build -ldflags "${LDFLAGS}" -o bin/TorpedoDetect ./cmd/server
echo "==> done: bin/TorpedoDetect"
