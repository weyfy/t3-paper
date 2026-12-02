#!/bin/bash
# Copies dist/t3paper to the tablet's AppLoad folder and, with --key, the settings file
# ~/.config/t3paper/config.json ({"url", "token"}), then runs the helper's self-check on the tablet.
# The tablet is reached over its USB cable at root@10.11.99.1 (reMarkable's USB network); TABLET_HOST picks another
# address (e.g. the tablet's Wi-Fi address). TABLET_VIA runs the copy through another computer that has the cable
# and the key, e.g. TABLET_VIA=desk. TABLET_SSH replaces the whole route, e.g. TABLET_SSH="ssh -p 2222 root@tablet".
# APP_ID installs the app built with the same APP_ID (default t3paper) and its ~/.config/<APP_ID>/config.json.
set -euo pipefail
cd "$(dirname "$0")"
tablet() {  # through TABLET_VIA the command crosses two shells, so it is quoted once more for the second
  local host=root@${TABLET_HOST:-10.11.99.1}
  if [ -n "${TABLET_SSH:-}" ]; then $TABLET_SSH "$1"
  elif [ -n "${TABLET_VIA:-}" ]; then ssh -o BatchMode=yes "$TABLET_VIA" "ssh -o BatchMode=yes $host $(printf %q "$1")"
  else ssh "$host" "$1"; fi
}
copy_key=false
server_name= server_path=
while [ "$#" -gt 0 ]; do
  case "$1" in
    --key) copy_key=true; shift ;;
    --add-server) [ "$#" -ge 3 ] || exit 2; server_name=$2; server_path=$3; shift 3 ;;
    *) echo "Unknown install option" >&2; exit 2 ;;
  esac
done
id=${APP_ID:-t3paper}
dir=/home/root/xovi/exthome/appload/$id
[ -f dist/$id/backend/entry ] || { echo "run ./build.sh first" >&2; exit 1; }
tar cf - -C dist $id | tablet "rm -rf $dir.new && mkdir $dir.new && tar xf - -C $dir.new && rm -rf $dir && mv $dir.new/$id $dir && rmdir $dir.new && chmod 755 $dir/backend/entry"
if "$copy_key"; then
  tablet "umask 077; mkdir -p /home/root/.config/$id && cat > /home/root/.config/$id/config.json" < ~/.config/$id/config.json
fi
if [ -n "$server_name" ]; then
  # POSIX single quoting survives the tablet shell, including apostrophes in names.
  quote() { local value=${1//\'/\'\\\'\'}; printf "'%s'" "$value"; }
  tablet "$dir/backend/entry --add-server $(quote "$server_name") $(quote "$server_path")"
fi
tablet "$dir/backend/entry --check"
echo "Installed. On the tablet: AppLoad, tap its reload button once, then $(sed -n 's/.*"name": "\(.*\)".*/\1/p' dist/$id/manifest.json)."
