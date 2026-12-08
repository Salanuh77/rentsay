#!/usr/bin/env bash
# Run as root on either pilot. Only the QA machine installs desktop dependencies.
set -euo pipefail
mode=${1:?usage: install.sh qa|live}
[[ $(id -u) == 0 && ( $mode == live || $mode == qa ) ]] || exit 2
case "$mode:$(hostname -s)" in qa:rentsay-qa|live:rentsay-web) ;; *) echo "wrong host for mode"; exit 1;; esac
here=$(cd "$(dirname "$0")" && pwd)
export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l
packages=(tmux iptables python3 util-linux)
if [[ $mode == qa ]]; then packages+=(xvfb xauth xdotool scrot python3-websocket); command -v google-chrome >/dev/null; fi
apt-get -o DPkg::Lock::Timeout=180 install -y --no-install-recommends "${packages[@]}" >/dev/null
install -d -m 0755 /usr/local/lib/rentsay-lanes
install -m 0755 "$here/firewall.sh" "$here/session.sh" /usr/local/lib/rentsay-lanes/
install -m 0755 "$here/operator.sh" /usr/local/bin/rentsay-lane
install -m 0755 "$here/job.py" /usr/local/bin/rentsay-lane-job
printf '%s\n' "$mode" >/usr/local/lib/rentsay-lanes/mode
install -m 0644 "$here/firewall.service" /etc/systemd/system/rentsay-lane-firewall.service
install -m 0644 "$here/session.service" /etc/systemd/system/rentsay-lane@.service
if [[ $mode == live ]]; then
  install -d -m 0755 /etc/systemd/system/rentsay-lane@.service.d
  printf '[Service]\nMemoryHigh=128M\nMemoryMax=192M\nCPUQuota=20%%\nTasksMax=96\n' >/etc/systemd/system/rentsay-lane@.service.d/pilot-budget.conf
fi
for lane in api frontend acceptance; do
  user="rentsay-$lane"
  if ! id "$user" >/dev/null 2>&1; then useradd -m -U -s /bin/bash "$user"; fi
  [[ $(id -Gn "$user") == "$user" ]] || { echo "Unexpected supplementary groups for $user"; exit 1; }
  home=$(getent passwd "$user" | cut -d: -f6)
  [[ $home == "/home/$user" ]] || exit 1
  chmod 0700 "$home"
  install -d -m 0700 -o "$user" -g "$user" "$home/workspace"
done
if [[ $mode == qa ]]; then
  install -m 0755 "$here/check-property.py" /usr/local/lib/rentsay-lanes/check-property.py
  install -m 0755 "$here/desktop.py" /usr/local/bin/rentsay-lane-desktop
  if id rentsayqa >/dev/null 2>&1; then
    # The private runner checkout and registration must be inaccessible to lane users.
    chmod 0700 /opt/rentsay-runner /home/rentsayqa
    temp=$(mktemp)
    for lane in api frontend acceptance; do
      printf 'rentsayqa ALL=(rentsay-%s) NOPASSWD: /usr/local/bin/rentsay-lane-desktop smoke, /usr/local/bin/rentsay-lane-desktop artifact\n' "$lane" >>"$temp"
    done
    visudo -cf "$temp" >/dev/null
    install -m 0440 "$temp" /etc/sudoers.d/rentsay-lane-qa
    rm -f "$temp"
  fi
fi
systemctl daemon-reload
systemctl enable rentsay-lane-firewall.service >/dev/null
systemctl reload-or-restart rentsay-lane-firewall.service
for lane in api frontend acceptance; do systemctl enable --now "rentsay-lane@$lane.service" >/dev/null; done
for lane in api frontend acceptance; do
  for _ in $(seq 1 50); do
    /usr/local/bin/rentsay-lane status "$lane" >/dev/null 2>&1 && break
    sleep .1
  done
  /usr/local/bin/rentsay-lane status "$lane"
done
