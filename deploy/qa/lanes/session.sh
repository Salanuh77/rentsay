#!/bin/bash
set -euo pipefail
lane=$1
sock=/run/rentsay-lane-$lane/tmux.sock
tmux -S "$sock" -f /dev/null new-session -d -s "$lane" -n shell -c "$HOME/workspace"
# Stay in the same service cgroup as all descendant shells and on-demand browsers.
while tmux -S "$sock" has-session -t "=$lane" 2>/dev/null; do sleep 5; done
