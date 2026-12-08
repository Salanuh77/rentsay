#!/bin/bash
set -euo pipefail
action=${1:-}; lane=${2:-}
case "$lane" in api|frontend|acceptance) ;; *) echo 'Usage: rentsay-lane attach|status api|frontend|acceptance' >&2; exit 2;; esac
u="rentsay-$lane"; sock="/run/rentsay-lane-$lane/tmux.sock"
case "$action" in
 attach) command=(tmux -S "$sock" attach-session -t "=$lane");;
 status) command=(tmux -S "$sock" list-sessions -F '#{session_name} windows=#{session_windows} attached=#{session_attached}');;
 *) exit 2;;
esac
if [[ $(id -un) == "$u" ]]; then exec "${command[@]}"; else exec sudo -n -u "$u" -- "${command[@]}"; fi
