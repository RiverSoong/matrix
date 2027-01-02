#!/usr/bin/env bash
# Headless smoke test for the Eisenhower Matrix app.
#
# Builds with the vivahead tag, starts the app with VIVA_HEADLESS=1 against a
# throwaway HOME (so the real database is untouched), and drives it through the
# line protocol: create a task, switch language, check the layout for clipping,
# overlaps and unreachable controls.
#
# The headless animation clock only moves when told, so `settle` (play the clock
# until the frame is quiet) must run before `layout`: a toast mid-slide-in sits
# outside the window and is reported as a false positive.
set -euo pipefail

cd "$(dirname "$0")/.."
OUT="$(mktemp -d)"
cleanup() { rm -rf "$OUT" 2>/dev/null || true; }
trap cleanup EXIT

# Run the app (prebuilt below) with a command script on stdin; each line is one
# protocol command. The throwaway HOME keeps os.UserConfigDir() (and the SQLite
# file the app opens there) away from the real profile.
app_home() {
  # Use a dedicated MCP port so a running Matrix instance on 8765 cannot make
  # the headless LAN-access check fail with "address already in use".
  VIVA_HEADLESS=1 MATRIX_MCP_PORT="${MATRIX_MCP_PORT:-18765}" HOME="$1" "$OUT/matrix"
}

app() {
  app_home "$OUT/home"
}

# expect_clean_layout asserts the layout command reports zero problems.
expect_clean_layout() {
  local out="$1"
  if grep -qE '^[a-z]+ [1-9][0-9]* problems$' "$out" || ! grep -q '^ok 0 problems$' "$out"; then
    cat "$out"
    echo "FAIL: layout reported problems" >&2
    exit 1
  fi
}

echo "== build (vivahead)"
go build -tags vivahead -o "$OUT/matrix" ./cmd/matrix
mkdir -p "$OUT/home"

echo "== empty board: layout clean"
printf 'layout\nquit\n' | app > "$OUT/o1" || { cat "$OUT/o1"; exit 1; }
expect_clean_layout "$OUT/o1"

echo "== create a task: + -> 写周报 -> 保存"
printf 'click "+"\ntype 写周报\nclick "保存"\nsettle\ntexts\nlayout\nquit\n' | app > "$OUT/o2" || { cat "$OUT/o2"; exit 1; }
grep -q '"写周报"' "$OUT/o2" || { cat "$OUT/o2"; echo "FAIL: created task missing after save" >&2; exit 1; }
expect_clean_layout "$OUT/o2"

echo "== dedicated settings page: AI entry point and min-window layout clean"
printf 'resize 720 520\nclick "设置"\nsettle\ntexts\nlayout\nquit\n' | app > "$OUT/o8" || { cat "$OUT/o8"; exit 1; }
expect_clean_layout "$OUT/o8"
grep -q '"AI 设置页"' "$OUT/o8" || { cat "$OUT/o8"; echo "FAIL: AI settings entry missing from settings page" >&2; exit 1; }
grep -q '"配色"' "$OUT/o8" || { cat "$OUT/o8"; echo "FAIL: palette picker missing from settings page" >&2; exit 1; }

echo "== switch to English and persist across restart (isolated HOME)"
mkdir -p "$OUT/en-home"
printf 'click "设置"\nsettle\nclick "En"\nsettle\nclick "Board"\nsettle\ntexts\nquit\n' | app_home "$OUT/en-home" > "$OUT/o3" || { cat "$OUT/o3"; exit 1; }
grep -q '"Urgent & Important"' "$OUT/o3" || { cat "$OUT/o3"; echo "FAIL: titlebar did not switch to English" >&2; exit 1; }
printf 'texts\nquit\n' | app_home "$OUT/en-home" > "$OUT/o3b" || { cat "$OUT/o3b"; exit 1; }
grep -q '"Urgent & Important"' "$OUT/o3b" || { cat "$OUT/o3b"; echo "FAIL: English setting did not persist" >&2; exit 1; }

echo "== board view with a task: layout clean"
printf 'click "看板"\nsettle\nlayout\nquit\n' | app > "$OUT/o4" || { cat "$OUT/o4"; exit 1; }
expect_clean_layout "$OUT/o4"

echo "== AI settings page and Cmd+N quick-create: layout clean"
printf 'click "设置"\nsettle\nclick "AI 设置页"\nsettle\ntexts\nlayout\nscroll 360 300 0 600\nsettle\ntexts\nlayout\nkey "cmd+n"\nsettle\ntexts\nquit\n' | app > "$OUT/o6" || { cat "$OUT/o6"; exit 1; }
expect_clean_layout "$OUT/o6"
grep -q '"应用超时"' "$OUT/o6" || { cat "$OUT/o6"; echo "FAIL: AI timeout control missing from AI settings page" >&2; exit 1; }
grep -q '"推荐指数锚点（满分 10 星）"' "$OUT/o6" || { cat "$OUT/o6"; echo "FAIL: AI settings page missing" >&2; exit 1; }
grep -q '"新建任务"' "$OUT/o6" || { cat "$OUT/o6"; echo "FAIL: Cmd+N did not open the editor" >&2; exit 1; }

echo "== inline palette picker and custom colour fields: layout clean"
printf 'click "设置"\nsettle\nclick "深海蓝"\nsettle\nclick "自定义配色"\nsettle\ntexts\nlayout\nquit\n' | app > "$OUT/o7" || { cat "$OUT/o7"; exit 1; }
expect_clean_layout "$OUT/o7"
grep -q '"深海蓝"' "$OUT/o7" || { cat "$OUT/o7"; echo "FAIL: palette presets missing" >&2; exit 1; }
grep -q '"四象限颜色"' "$OUT/o7" || { cat "$OUT/o7"; echo "FAIL: inline custom colour fields missing" >&2; exit 1; }
grep -q '"#3D6FA8"' "$OUT/o7" || { cat "$OUT/o7"; echo "FAIL: custom colours were not seeded from the current preset" >&2; exit 1; }

echo "== stats page: min-window and English layout clean"
printf 'resize 720 520\nclick "统计"\nsettle\ntexts\nlayout\nquit\n' | app > "$OUT/o9" || { cat "$OUT/o9"; exit 1; }
expect_clean_layout "$OUT/o9"
grep -q '"已逾期"' "$OUT/o9" || { cat "$OUT/o9"; echo "FAIL: overdue metric missing from stats page" >&2; exit 1; }
printf 'resize 720 520\nclick "Stats"\nsettle\ntexts\nlayout\nquit\n' | app_home "$OUT/en-home" > "$OUT/o10" || { cat "$OUT/o10"; exit 1; }
expect_clean_layout "$OUT/o10"
grep -q '"Overdue"' "$OUT/o10" || { cat "$OUT/o10"; echo "FAIL: overdue metric missing from English stats page" >&2; exit 1; }

echo "== min-window and English board/list layout clean"
printf 'resize 720 520\nlayout\nclick "列表"\nlayout\nquit\n' | app > "$OUT/o12" || { cat "$OUT/o12"; exit 1; }
expect_clean_layout "$OUT/o12"
printf 'resize 720 520\nlayout\nclick "List"\nlayout\nquit\n' | app_home "$OUT/en-home" > "$OUT/o13" || { cat "$OUT/o13"; exit 1; }
expect_clean_layout "$OUT/o13"

echo "== MCP LAN access and token settings: layout clean"
printf 'resize 720 520\nclick "设置"\nsettle\nscroll 360 300 0 600\nsettle\nclick "供其他 Agent 调用："\nsettle\nscroll 360 300 0 200\nsettle\nclick "允许局域网访问："\nsettle\ntexts\nlayout\nquit\n' | app > "$OUT/o11" || { cat "$OUT/o11"; exit 1; }
expect_clean_layout "$OUT/o11"
grep -q '"访问令牌"' "$OUT/o11" || { cat "$OUT/o11"; echo "FAIL: MCP token field missing" >&2; exit 1; }
grep -q '"重新生成"' "$OUT/o11" || { cat "$OUT/o11"; echo "FAIL: MCP token regenerate button missing" >&2; exit 1; }

echo "== close button hides the window, quit ends the app"
printf 'requestclose\nwindows\nquit\n' | app > "$OUT/o5" || { cat "$OUT/o5"; exit 1; }
grep -q 'hidden=true' "$OUT/o5" || { cat "$OUT/o5"; echo "FAIL: close button did not hide the window" >&2; exit 1; }
grep -q 'windows=1' "$OUT/o5" || { cat "$OUT/o5"; echo "FAIL: app exited on close button" >&2; exit 1; }

echo "== all checks passed"