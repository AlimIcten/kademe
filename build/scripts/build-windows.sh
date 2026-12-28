#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WAILS_BIN="${WAILS_BIN:-$(command -v wails || echo "$HOME/go/bin/wails")}"

cd "$ROOT_DIR"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "$WAILS_BIN" build -platform windows/amd64
echo "Windows derlemesi tamamlandı: $ROOT_DIR/build/bin/engel-asici.exe"
