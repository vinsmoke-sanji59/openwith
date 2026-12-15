#!/bin/sh
# Phase 0：验证写入通道（会真实改动 .txt 的默认打开方式，结束时尽量还原）
#
# 要回答两个问题：
#   Q1 从 .app 内 exec 的 helper，弹窗能否被点击并返回成功？
#   Q2 第二次改到同一个 app 时，是否还要再点一次？（决定 apply 的可用性）
#
# 运行： sh scripts/phase0-write.sh
set -u
# 支持从任意目录执行：切到仓库根目录
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$SCRIPT_DIR/.." && pwd)
cd "$ROOT" || { echo "无法进入 $ROOT"; exit 1; }
BIN=${BIN:-./build/openwith}
TARGET=${TARGET:-.txt}

if [ ! -x "$BIN" ]; then
  echo "找不到可执行文件：$BIN"
  echo "当前目录：$(pwd)"
  echo "请先在 $ROOT 执行： make build"
  exit 1
fi

json_get() {
  python3 -c '
import json, sys
try:
    print(json.load(sys.stdin).get("'"$1"'") or "")
except Exception:
    print("")
'
}

ORIG=$("$BIN" which "$TARGET" --json | json_get bundle_id)
LAST_SECS=0
first_secs=0
third_secs=0
echo "目标        : $TARGET"
echo "当前默认    : ${ORIG:-(无)}"
[ -n "$ORIG" ] || { echo "读不到原值，中止（否则无法还原）"; exit 1; }

APP=$("$BIN" candidates "$TARGET" --json | python3 -c '
import json, sys
cur = sys.argv[1] if len(sys.argv) > 1 else ""
try:
    d = json.load(sys.stdin)
except Exception:
    sys.exit(0)
cands = [c["bundle_id"] for c in (d.get("candidates") or []) if c["bundle_id"] != cur]
for bid in cands:
    if not bid.startswith("com.apple."):
        print(bid); sys.exit(0)
if cands:
    print(cands[0])
' "$ORIG")
[ -n "$APP" ] || { echo "找不到第三方候选应用，中止"; exit 1; }
echo "试验用 app  : $APP"
echo "原值（还原目标）: $ORIG"
echo

restore() {
  echo "== 还原 $TARGET -> ${ORIG}（若弹窗请点允许）"
  "$BIN" set "$TARGET" "$ORIG" >/dev/null 2>&1
  now=$("$BIN" which "$TARGET" --json | json_get bundle_id)
  if [ "$now" = "$ORIG" ]; then echo "   已还原 ✅"; else echo "   ⚠️ 当前为 ${now:-无}，请手动还原（Finder: 显示简介 → 打开方式 → 全部更改）"; fi
}
trap 'restore' INT TERM

run() {
  label="$1"; shift
  echo "== $label"
  start=$(date +%s)
  "$BIN" set "$@"
  rc=$?
  end=$(date +%s)
  LAST_SECS=$((end - start))
  echo "   退出码=$rc 耗时=${LAST_SECS}s  （≈9~60s 且退出码 2 = 弹窗没人点/超时）"
  echo
  return $rc
}

run "第 1 次：$TARGET -> ${APP}        ← 现在去点弹窗里的 Use \"...\"" "$TARGET" "$APP"
first=$?
first_secs=$LAST_SECS

run "第 2 次：$TARGET -> ${ORIG}（还原）" "$TARGET" "$ORIG"

run "第 3 次：$TARGET -> ${APP}（同一 app 第二次）← 看这里是否还弹窗" "$TARGET" "$APP"
third=$?
third_secs=$LAST_SECS

run "第 4 次：$TARGET -> ${ORIG}（最终还原）" "$TARGET" "$ORIG"

echo "====================================="
if [ "$first" -eq 0 ]; then
  echo "Q1 写入通道：可用 ✅（第 1 次成功，耗时 ${first_secs}s）"
else
  echo "Q1 写入通道：❌ 失败或未点击（退出码 $first，耗时 ${first_secs}s）"
fi
if [ "$third" -ne 0 ]; then
  echo "Q2 再次写入：❌ 未成功（退出码 $third）"
elif [ "${third_secs:-99}" -le 1 ]; then
  echo "Q2 再次写入：静默通过（耗时 ${third_secs}s，无需点击）→ apply 可以批量"
else
  echo "Q2 再次写入：仍需点击（耗时 ${third_secs}s）→ apply 必须逐条人工确认"
fi
trap - INT TERM
restore
