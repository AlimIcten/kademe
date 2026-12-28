#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WAILS_BIN="${WAILS_BIN:-$(command -v wails || echo "$HOME/go/bin/wails")}"

cd "$ROOT_DIR"
"$WAILS_BIN" build -tags webkit2_41
echo "Linux derlemesi tamamlandı: $ROOT_DIR/build/bin/engel-asici"
