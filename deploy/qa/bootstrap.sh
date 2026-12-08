#!/usr/bin/env bash
set -euo pipefail
# Startup script for the private repo's dedicated QA host. It never receives a
# production database URL, mail credential or attached cloud service account.
export DEBIAN_FRONTEND=noninteractive
root=/opt/rentsay-runner
if [[ -f "$root/.installed" ]]; then exit 0; fi
apt-get update -q
apt-get install -y --no-install-recommends ca-certificates curl gnupg git docker.io jq build-essential python3-venv
curl -fsSL --retry 3 https://dl.google.com/linux/linux_signing_key.pub | gpg --dearmor --yes -o /usr/share/keyrings/google-chrome.gpg
echo 'deb [arch=amd64 signed-by=/usr/share/keyrings/google-chrome.gpg] https://dl.google.com/linux/chrome/deb/ stable main' >/etc/apt/sources.list.d/google-chrome.list
apt-get update -q
apt-get install -y --no-install-recommends google-chrome-stable
systemctl enable --now docker
id rentsayqa >/dev/null 2>&1 || useradd -m -s /bin/bash rentsayqa
usermod -aG docker rentsayqa
install -d -o rentsayqa -g rentsayqa "$root"
archive=$(mktemp)
trap 'rm -f "$archive"' EXIT
curl -fsSL --retry 3 https://github.com/actions/runner/releases/download/v2.338.2/actions-runner-linux-x64-2.338.2.tar.gz -o "$archive"
echo "baebf204307bac6193480852732f0aba2ae97b6c5597c244f4d5558390147c40  $archive" | sha256sum -c -
tar -xzf "$archive" -C "$root"
chown -R rentsayqa:rentsayqa "$root"
install -d /etc/rentsay-qa
cat >/etc/rentsay-qa/finished.sh <<'HOOK'
#!/bin/sh
sudo -n /usr/sbin/shutdown -P +3
HOOK
cat >/etc/rentsay-qa/started.sh <<'HOOK'
#!/bin/sh
sudo -n /usr/sbin/shutdown -c || true
HOOK
chmod 755 /etc/rentsay-qa/{started,finished}.sh
echo 'rentsayqa ALL=(root) NOPASSWD: /usr/sbin/shutdown -P +3, /usr/sbin/shutdown -c' >/etc/sudoers.d/rentsay-qa-power
chmod 0440 /etc/sudoers.d/rentsay-qa-power
visudo -cf /etc/sudoers.d/rentsay-qa-power
touch "$root/.installed"
