#!/usr/bin/env bash
# Run as root on the dedicated Debian instance, with its new rentsay-data disk attached.
set -euo pipefail
test "$(id -u)" = 0
disk=/dev/disk/by-id/google-rentsay-data
test -b "$disk"
mkdir -p /srv/rentsay/data /opt/rentsay
if ! blkid "$disk" >/dev/null; then
  if [ -n "$(lsblk -nrpo FSTYPE "$disk" | tr -d '[:space:]')" ]; then
    echo "Disk contains an existing filesystem; refusing initialization" >&2
    exit 1
  fi
  mkfs.ext4 -L rentsay-data "$disk"
fi
uuid=$(blkid -s UUID -o value "$disk")
if ! grep -Fq "UUID=$uuid " /etc/fstab; then
  echo "UUID=$uuid /srv/rentsay/data ext4 defaults 0 2" >> /etc/fstab
fi
if ! mountpoint -q /srv/rentsay/data; then mount /srv/rentsay/data; fi
mkdir -p /srv/rentsay/data/{postgres,objects,caddy}
if ! command -v docker >/dev/null; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y ca-certificates curl python3
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/debian/gpg -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  . /etc/os-release
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/debian $VERSION_CODENAME stable" > /etc/apt/sources.list.d/docker.list
  apt-get update -qq
  apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
fi
systemctl enable --now docker
if ! swapon --show --noheadings | grep -q .; then
  if [ ! -e /var/swap-rentsay ]; then
    fallocate -l 2G /var/swap-rentsay
    chmod 600 /var/swap-rentsay
    mkswap /var/swap-rentsay
  fi
  swapon /var/swap-rentsay
  grep -q '^/var/swap-rentsay ' /etc/fstab || echo '/var/swap-rentsay none swap sw 0 0' >> /etc/fstab
fi
