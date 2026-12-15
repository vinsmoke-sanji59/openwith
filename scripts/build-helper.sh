#!/bin/sh
# 构建 OpenWithHelper.app 到 build/ 目录（ad-hoc 签名）。
set -e
cd "$(dirname "$0")/.."
OUT=build/OpenWithHelper.app
SRC=helper/OpenWithHelper
mkdir -p "$OUT/Contents/MacOS"
swiftc -O -o "$OUT/Contents/MacOS/OpenWithHelper" "$SRC/main.swift"
cp "$SRC/Info.plist" "$OUT/Contents/Info.plist"
codesign --force --sign - "$OUT" >/dev/null 2>&1 || echo "warn: codesign failed (弹窗可能无法正常响应)"
echo "built $OUT"
