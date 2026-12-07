#!/usr/bin/env bash
# Regenerates assets/screenshots/*.png from real example output.
#
# Each example runs with colour forced on and its output piped, so live widgets
# print their one-line summary and secure fields are redacted. The line ranges
# below pick the interesting part of each run; if an example's output changes,
# check its range still makes sense.
#
# Needs python3, rsvg-convert (librsvg) and magick (ImageMagick 7).
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
work=${TMPDIR:-/tmp}/velocity-screenshots
out=$root/assets/screenshots
mkdir -p "$work" "$out"

for tool in python3 rsvg-convert magick; do
  command -v "$tool" >/dev/null || { echo "missing $tool" >&2; exit 1; }
done

capture() {
  (cd "$root" && FORCE_COLOR=1 COLUMNS=100 go run "./examples/$1") >| "$work/$1.ansi" 2>&1
}

# shot <png name> <example> <sed line spec> <columns>
shot() {
  local name=$1 example=$2 spec=$3 cols=$4
  if [ -z "${captured[$example]:-}" ]; then
    capture "$example"
    captured[$example]=1
  fi
  sed -n "$spec" "$work/$example.ansi" >| "$work/$name.slice"
  python3 -I "$root/scripts/screenshots/ansi2svg.py" "$work/$name.slice" "$work/$name.svg" \
    --cols "$cols" --fit --title "go run ./examples/$example"
  rsvg-convert -z 1.5 "$work/$name.svg" -o "$work/$name.png"
  magick "$work/$name.png" -colors 192 -strip "PNG8:$out/$name.png"
  echo "$name.png"
}

declare -A captured

shot hero         terminal-velocity '27,28p;83,87p;93,98p;116,130p' 128
shot basic        basic             '1,19p'                          110
shot status       status-items      '1,13p'                          110
shot groups       groups            '1,17p'                          110
shot continuation continuation      '1,16p'                          110
shot components   component-logging '1,21p'                          110
shot secure       secure            '1,12p'                          110
shot json         json-logging      '1,14p'                          110
shot tables       tables            '3,23p'                          110
shot pretty       pretty-output     '1,45p'                          110
shot themes       themes            '2,13p;56,67p;83,94p'            110
shot slog         slog-bridge       '1,9p'                           110
shot progress     progress          '1,19p'                          110
