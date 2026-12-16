#!/bin/sh
# 构建 OpenWithHelper.app 到 internal/helperasset/（供 go:embed 打进主二进制；ad-hoc 签名）。
set -e
cd "$(dirname "$0")/.."
OUT=internal/helperasset/OpenWithHelper.app
SRC=helper/OpenWithHelper
# 只清生成物，保留 Contents/Resources/PLACEHOLDER 占位（保证未构建时 go:embed 也能编译）
# 注意：占位不能放 .app 根目录，否则 codesign 会报 unsealed contents in bundle root
rm -rf "$OUT/Contents/MacOS" "$OUT/Contents/_CodeSignature"
mkdir -p "$OUT/Contents/MacOS"
swiftc -O -o "$OUT/Contents/MacOS/OpenWithHelper" "$SRC/main.swift"
cp "$SRC/Info.plist" "$OUT/Contents/Info.plist"
codesign --force --sign - "$OUT"
codesign --verify --strict "$OUT"
echo "built $OUT"
