#!/bin/bash
# Verify isolation during an idle QA window. An existing interactive desktop stays untouched.
set -euo pipefail
[[ $(hostname -s) == rentsay-qa && $(id -u) == 0 ]] || exit 2
lanes=(api frontend acceptance)
tmp=$(mktemp -d)
declare -a started=() pids=()
cleanup() {
  for lane in "${started[@]}"; do sudo -u "rentsay-$lane" rentsay-lane-desktop stop; done
  for lane in "${lanes[@]}"; do [[ ! -f "$tmp/$lane" ]] || rm "$tmp/$lane"; done
  rmdir "$tmp"
}
trap cleanup EXIT
for lane in "${lanes[@]}"; do
  sudo -u "rentsay-$lane" rentsay-lane-desktop smoke >"$tmp/$lane" &
  pids+=("$!")
done
for p in "${pids[@]}"; do wait "$p"; done
for lane in "${lanes[@]}"; do cat "$tmp/$lane"; done
for lane in "${lanes[@]}"; do
  sudo -u "rentsay-$lane" rentsay-lane-desktop start
  started+=("$lane")
done
for target in 0 1 2; do
  owner=rentsay-${lanes[$target]}
  for source in "${lanes[@]}"; do
    [[ "rentsay-$source" != "$owner" ]] || continue
    as=(sudo -u "rentsay-$source")
    if "${as[@]}" curl --noproxy '*' -fsS --max-time 2 "http://127.0.0.1:$((19231+target))/json/version" >/dev/null 2>&1; then exit 1; fi
    if "${as[@]}" env DISPLAY=":$((91+target))" XAUTHORITY="/run/rentsay-lane-${lanes[$target]}/Xauthority" xdotool getdisplaygeometry >/dev/null 2>&1; then exit 1; fi
    if "${as[@]}" tmux -S "/run/rentsay-lane-${lanes[$target]}/tmux.sock" list-sessions >/dev/null 2>&1; then exit 1; fi
    printf 'Verified private CDP, X11 and tmux: %s -> %s\n' "$source" "${lanes[$target]}"
  done
done
