#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-0.1.2}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
OUT_DIR="${ROOT_DIR}/dist"
STAGE_DIR="$(mktemp -d)"
PKG_ROOT="${STAGE_DIR}/root"

cleanup() {
  rm -rf "${STAGE_DIR}"
}
trap cleanup EXIT

mkdir -p "${OUT_DIR}" "${PKG_ROOT}/usr/local/bin" "${PKG_ROOT}/usr/local/share/doc/microcompute"

echo "Building darwin/amd64 and darwin/arm64 binaries for v${VERSION}..."
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w -X main.version=${VERSION}" -o "${STAGE_DIR}/microcompute-amd64" "${ROOT_DIR}/cmd/microcompute"
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w -X main.version=${VERSION}" -o "${STAGE_DIR}/microcompute-arm64" "${ROOT_DIR}/cmd/microcompute"

echo "Creating macOS universal binary via lipo..."
lipo -create -output "${PKG_ROOT}/usr/local/bin/microcompute" "${STAGE_DIR}/microcompute-amd64" "${STAGE_DIR}/microcompute-arm64"
chmod 0755 "${PKG_ROOT}/usr/local/bin/microcompute"

cp "${ROOT_DIR}/README.md" "${PKG_ROOT}/usr/local/share/doc/microcompute/README.md"
cp "${ROOT_DIR}/LICENSE" "${PKG_ROOT}/usr/local/share/doc/microcompute/LICENSE"
cp "${ROOT_DIR}/THIRD_PARTY_NOTICES.md" "${PKG_ROOT}/usr/local/share/doc/microcompute/THIRD_PARTY_NOTICES.md"

PKG_NAME="microcompute_${VERSION}_darwin_universal.pkg"
pkgbuild \
  --root "${PKG_ROOT}" \
  --identifier "io.github.willcolsonrx.microcompute" \
  --version "${VERSION}" \
  --install-location "/" \
  "${OUT_DIR}/${PKG_NAME}"

(cd "${OUT_DIR}" && shasum -a 256 "${PKG_NAME}" > "${PKG_NAME}.sha256")
echo "Created ${OUT_DIR}/${PKG_NAME}"
