#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OUT_DIR="$ROOT_DIR/build/bin/windows-release"
ZAPRET_DIR="$OUT_DIR/zapret"
TMP_ZIP="$(mktemp --suffix=.zip)"
TMP_EXTRACT="$(mktemp -d)"

trap 'rm -f "$TMP_ZIP"; rm -rf "$TMP_EXTRACT"' EXIT

if [ ! -f "$ROOT_DIR/build/bin/engel-asici.exe" ]; then
  echo "Önce build-windows.sh çalıştırın." >&2
  exit 1
fi

echo "Resmi bol-van/zapret-win-bundle indiriliyor..."
curl -fsSL "https://github.com/bol-van/zapret-win-bundle/archive/refs/heads/master.zip" -o "$TMP_ZIP"
unzip -q "$TMP_ZIP" -d "$TMP_EXTRACT"

BUNDLE_SRC="$(find "$TMP_EXTRACT" -type d -name zapret-winws | head -n 1)"
if [ -z "$BUNDLE_SRC" ]; then
  echo "zapret-winws dizini arşivde bulunamadı." >&2
  exit 1
fi

rm -rf "$OUT_DIR"
mkdir -p "$ZAPRET_DIR"
cp "$ROOT_DIR/build/bin/engel-asici.exe" "$OUT_DIR/"
cp -a "$BUNDLE_SRC"/. "$ZAPRET_DIR/"

echo "Hazır Windows paketi oluşturuldu: $OUT_DIR"
