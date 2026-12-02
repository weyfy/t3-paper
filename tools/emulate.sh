#!/bin/bash
# Runs dist/pc/t3paper in AppLoad's PC emulator (Xvfb, the tablet at half size) against the T3 named in
# ~/.config/t3paper/config.json, with the tablet's own fonts (copied to ~/.cache/t3paper-fonts, see README).
# The screen lies on its side, 1080x810, as the tablet does with its keyboard; T3PAPER_ORIENTATION=portrait
# gives 810x1080. T3PAPER_SCALE=1 gives the tablet's full size (2160x1620): every pixel as on the device, for
# pictures; clicks then use full-size coordinates.
set -euo pipefail
cd "$(dirname "$0")/.."
shots=${T3PAPER_SHOTS:-/tmp/t3paper-emu}
config_dir=${T3PAPER_CONFIG_DIR:-$HOME/.config/t3paper}
container=${T3PAPER_EMULATOR_NAME:-t3paper-emu}
fonts=${T3PAPER_FONTS:-$HOME/.cache/t3paper-fonts}
# The X display inside the container. Containers share the host network, so X's abstract socket is shared too:
# two emulators at once need two numbers, or the second app draws on the first one's screen.
display=${T3PAPER_DISPLAY:-99}
orientation=${T3PAPER_ORIENTATION:-landscape}
scale=${T3PAPER_SCALE:-2}
case "${1:-start}" in
demo)  # the app against backend/demo: invented chats, no T3 server and no settings file needed (./build.sh demo first)
  test -x dist/demo/t3paper-demo || { echo "Missing dist/demo/t3paper-demo: run ./build.sh demo" >&2; exit 1; }
  demo_dir=${TMPDIR:-/tmp}/t3paper-demo-config; mkdir -p "$demo_dir"
  printf '{"url": "http://127.0.0.1:%s", "token": "demo"}\n' "${T3PAPER_DEMO_PORT:-37730}" > "$demo_dir/config.json"
  T3PAPER_CONFIG_DIR="$demo_dir" T3PAPER_DEMO=1 exec "$0" start ;;
start)
  test -f "$config_dir/config.json" || { echo "Missing $config_dir/config.json" >&2; exit 1; }
  font_mount=()
  if [ -d "$fonts" ]; then
    font_mount=(-v "$fonts:/usr/share/fonts:ro")
  else
    echo "Tablet font cache missing; using the image's Noto fonts." >&2
  fi
  demo_mount=()
  if [ -n "${T3PAPER_DEMO:-}" ]; then demo_mount=(-v "$PWD/dist/demo:/demo:ro"); fi
  mkdir -p "$shots"
  docker rm -f "$container" >/dev/null 2>&1 || true
  docker run -d --name "$container" --network host -e LANG=C.UTF-8 -e DISPLAY=":$display" -e XNUM="$display" -e T3PAPER_CONFIG=/cfg/config.json \
    -v "$config_dir:/cfg:ro" "${font_mount[@]}" -v "$PWD/dist/pc:/opt/appload/applications_root:ro" -v "$shots:/shots" -w /opt/appload \
    -e APP_ID="${APP_ID:-t3paper}" -e T3PAPER_BACKLIGHT=/tmp/backlight \
    -e ORIENTATION="$orientation" -e SCALE="$scale" -e DEMO="${T3PAPER_DEMO:-}" -e DEMO_PORT="${T3PAPER_DEMO_PORT:-37730}" "${demo_mount[@]}" \
    t3paper-tools sh -c 'if [ -n "$DEMO" ]; then /demo/t3paper-demo -addr "127.0.0.1:$DEMO_PORT" & fi; mkdir -p /tmp/backlight/rm_frontlight; echo 2047 >/tmp/backlight/rm_frontlight/max_brightness;
      echo 819 >/tmp/backlight/rm_frontlight/brightness; w=1620; h=2160
      if [ "$ORIENTATION" = landscape ]; then w=2160; h=1620; fi
      sed -i "s#width: 1620 / 2#width: $((w / SCALE))#; s#height: 2160 / 2#height: $((h / SCALE))#; s#width: 1620\$#width: $w#; s#height: 2160\$#height: $h#" _start.qml
      rm -f /tmp/.X$XNUM-lock; Xvfb :$XNUM -screen 0 $((w / SCALE))x$((h / SCALE))x24 >/dev/null 2>&1 & sleep 1; exec ./appload "$APP_ID"' >/dev/null ;;
shot) docker exec "$container" import -window root "/shots/$2.png" && echo "$shots/$2.png" ;;
click) docker exec "$container" xdotool mousemove "$2" "$3" click 1 ;;
type) docker exec "$container" xdotool type --delay 20 "$2" ;;
log) docker logs "$container" 2>&1 | grep -v '^-\?[0-9]*$' | tail -"${2:-30}" ;;
stop) docker rm -f "$container" >/dev/null ;;
esac
