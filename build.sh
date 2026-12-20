#!/usr/bin/env bash
# Build Ujian Online PC.
#   ./build.sh windows 1.2.0 pemilik/repo   → dist/UjianOnline_windows_{amd64,386}.exe (bisa dari Linux/macOS)
#   ./build.sh linux   1.2.0 pemilik/repo   → dist/UjianOnline_linux_amd64 (WAJIB di Linux, butuh libwebkit2gtk-4.1-dev)
# Env opsional: KUNCI_SEGEL (harus SAMA di semua rilis, lihat README).
set -euo pipefail
cd "$(dirname "$0")"

TARGET="${1:-windows}"
VERSI="${2:-0.0.0-dev}"; VERSI="${VERSI#v}"
REPO="${3:-}"
MOD="github.com/codeteam22/exambro-pc/internal/versi"
ANGKA="${VERSI%%-*}"

LD="-s -w -X ${MOD}.Versi=${VERSI} -X ${MOD}.Dibangun=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
if [ -n "${REPO}" ]; then LD="${LD} -X ${MOD}.Repo=${REPO}"; fi  # kosong = repo bawaan di versi.go
if [ -n "${KUNCI_SEGEL:-}" ]; then LD="${LD} -X ${MOD}.KunciSegel=${KUNCI_SEGEL}"; fi

mkdir -p dist
case "$TARGET" in
  windows)
    go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64,386 \
      --product-version "${ANGKA}.0" --file-version "${ANGKA}.0"
    for ARCH in amd64 386; do
      echo "→ windows/${ARCH}"
      CGO_ENABLED=0 GOOS=windows GOARCH=$ARCH go build -trimpath -ldflags "${LD} -H windowsgui" \
        -o "dist/UjianOnline_windows_${ARCH}.exe" .
    done
    rm -f rsrc_windows_*.syso
    ;;
  linux)
    echo "→ linux/amd64"
    CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "${LD}" -o dist/UjianOnline_linux_amd64 .
    ;;
  *) echo "target tidak dikenal: $TARGET (windows|linux)"; exit 2 ;;
esac
ls -la dist
