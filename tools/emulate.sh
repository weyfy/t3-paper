#!/bin/bash
# Runs dist/pc/t3paper in AppLoad's PC emulator (Xvfb, 810x1080 = the tablet at half size) against the
# T3 named in ~/.config/t3paper/config.json, with the tablet's own fonts (copied to ~/.cache/t3paper-fonts, see README).
set -euo pipefail
cd "$(dirname "$0")/.."
shots=${T3PAPER_SHOTS:-/tmp/t3paper-emu}
config_dir=${T3PAPER_CONFIG_DIR:-$HOME/.config/t3paper}
container=${T3PAPER_EMULATOR_NAME:-t3paper-emu}
fonts=${T3PAPER_FONTS:-$HOME/.cache/t3paper-fonts}
# The X display inside the container. Containers share the host network, so X's abstract socket is shared too:
# two emulators at once need two numbers, or the second app draws on the first one's screen.
display=${T3PAPER_DISPLAY:-99}
case "${1:-start}" in
start)
  test -f "$config_dir/config.json" || { echo "Missing $config_dir/config.json" >&2; exit 1; }
  font_mount=()
  if [ -d "$fonts" ]; then
    font_mount=(-v "$fonts:/usr/share/fonts:ro")
  else
    echo "Tablet font cache missing; using the image's Noto fonts." >&2
  fi
  mkdir -p "$shots"
  docker rm -f "$container" >/dev/null 2>&1 || true
  docker run -d --name "$container" --network host -e LANG=C.UTF-8 -e DISPLAY=":$display" -e XNUM="$display" -e T3PAPER_CONFIG=/cfg/config.json \
    -v "$config_dir:/cfg:ro" "${font_mount[@]}" -v "$PWD/dist/pc:/opt/appload/applications_root:ro" -v "$shots:/shots" -w /opt/appload \
    -e APP_ID="${APP_ID:-t3paper}" -e T3PAPER_BACKLIGHT=/tmp/backlight \
    t3paper-tools sh -c 'mkdir -p /tmp/backlight/rm_frontlight; echo 2047 >/tmp/backlight/rm_frontlight/max_brightness;
      echo 819 >/tmp/backlight/rm_frontlight/brightness; rm -f /tmp/.X$XNUM-lock; Xvfb :$XNUM -screen 0 810x1080x24 >/dev/null 2>&1 & sleep 1; exec ./appload "$APP_ID"' >/dev/null ;;
shot) docker exec "$container" import -window root "/shots/$2.png" && echo "$shots/$2.png" ;;
click) docker exec "$container" xdotool mousemove "$2" "$3" click 1 ;;
type) docker exec "$container" xdotool type --delay 20 "$2" ;;
log) docker logs "$container" 2>&1 | grep -v '^-\?[0-9]*$' | tail -"${2:-30}" ;;
stop) docker rm -f "$container" >/dev/null ;;
esac
