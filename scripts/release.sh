#!/bin/sh
# 构建发布用单文件二进制到 dist/（每个架构内置对应架构的 OpenWithHelper.app）。
# 用法： sh scripts/release.sh
set -e
cd "$(dirname "$0")/.."

HELPER_OUT=internal/helperasset/OpenWithHelper.app
mkdir -p dist

build_arch() {
  arch="$1"
  case "$arch" in
    amd64) target_arch="x86_64" ;;
    *)     target_arch="$arch" ;;
  esac
  echo "==> building darwin/$arch"
  rm -rf "$HELPER_OUT/Contents/MacOS" "$HELPER_OUT/Contents/_CodeSignature"
  mkdir -p "$HELPER_OUT/Contents/MacOS"
  swiftc -O -target "${target_arch}-apple-macos12" \
    -o "$HELPER_OUT/Contents/MacOS/OpenWithHelper" helper/OpenWithHelper/main.swift
  cp helper/OpenWithHelper/Info.plist "$HELPER_OUT/Contents/Info.plist"
  codesign --force --sign - "$HELPER_OUT" >/dev/null
  codesign --verify --strict "$HELPER_OUT"
  GOARCH="$arch" CGO_ENABLED=1 go build -trimpath \
    -o "dist/openwith-darwin-${arch}" ./cmd/openwith
  echo "built dist/openwith-darwin-${arch}"
}

build_arch arm64
build_arch amd64
# 恢复本机（arm64）的内嵌 helper，并重新构建 build/openwith
build_arch arm64
make build >/dev/null

cd dist
shasum -a 256 openwith-darwin-* > SHA256SUMS
cat SHA256SUMS
