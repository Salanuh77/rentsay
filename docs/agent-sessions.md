# Agent sessions on RentSay

The live and QA Compute Engine instances each run three persistent tmux sessions, named `api`, `frontend` and `acceptance`. Each runs under its own Unix user, `rentsay-<lane>`, starts in `/home/rentsay-<lane>/workspace` and listens on `/run/rentsay-lane-<lane>/tmux.sock`. The home directory and socket directory are mode 0700. Git workspaces on the persistent disk survive shutdown. At boot systemd recreates a shell for each lane. Running programs and terminal scrollback end when the machine shuts down.

## Give RentSay work from your phone

Open **Codex** in the ChatGPT mobile app with the account that owns the RentSay cloud environment. Choose **Cloud**, select the environment connected to `Salanuh77/landlord-atlas`, and send your instructions. For example, “Test the property photo album on a small screen, fix any failures, and open a draft pull request.” You can close the app or put your laptop to sleep, then return to the chat to inspect the changes or give a follow-up. [Codex on mobile](https://learn.chatgpt.com/docs/mobile) · [Codex Cloud](https://learn.chatgpt.com/docs/cloud)

The environment owner can connect the private repository and publish the environment in [Codex Cloud settings](https://chatgpt.com/settings/codex-cloud). The default cloud environment can run a shell check before a repository is connected. For RentSay code changes, confirm that the repository appears in the selected environment.

Opening a pull request starts [GitHub verification](../.github/workflows/verify.yml). The [GCP QA workflow](../.github/workflows/gcp-qa.yml) tests `main` overnight or when dispatched manually from GitHub Actions. Each cloud chat has its own workspace. The tmux sessions below are for work launched directly on the RentSay VMs.

## Attach through IAP

Use the existing authorized GCP admin identity and the project's normal IAP SSH access. Both RentSay VPCs permit inbound SSH only from the IAP proxy range. The lane accounts have no admin or Docker group membership. No SSH credentials or cloud service credentials are provisioned for these accounts.

```sh
gcloud compute ssh rentsay-qa --project=rentsay-prod-297256085 --zone=us-central1-a --tunnel-through-iap --ssh-flag=-t --command="/usr/local/bin/rentsay-lane attach frontend"
```

Use `rentsay-web` for the live VM and substitute any lane name. Press Ctrl-B then D to detach while work continues. Use `rentsay-lane status api` via the same IAP command to inspect a session. The QA VM ordinarily stops after its batch job finishes.

## QA virtual desktops

From a QA lane shell, run these commands. Each desktop runs Chrome on a real X server in virtual memory. Browsers start on demand and close after twenty minutes or an explicit stop. A desktop consumes a private lane Chrome profile and Xauthority file. API uses display `:91` and localhost debugging port 19231, frontend uses `:92` and 19232, acceptance uses `:93` and 19233.

```sh
rentsay-lane-desktop start
eval "$(rentsay-lane-desktop env)"
xdotool search --onlyvisible --class '[Cc]hrome' getwindowname
curl --noproxy '*' -fsS "$RENTSAY_CDP/json/list"
rentsay-lane-desktop screenshot
rentsay-lane-desktop stop
```

The X server disables TCP connections. A private Xauthority cookie authenticates clients on its local Unix socket. Linux OUTPUT firewall rules limit each CDP TCP port to its owner UID. Connect locally inside the owner account. A session can use xdotool for native input and the Chrome DevTools Protocol for programmatic inspection. Capture the 1100×760 virtual display with `screenshot`. Use `artifact` to stream the latest PNG without exposing the lane's home directory.

## Unattended QA

On the QA runner, run one fixed smoke command per account. Each runs concurrently inside its existing tmux service cgroup, opens a local HTML fixture in foreground Chrome, enters a unique value through the X11 keyboard, reads it back using CDP and saves the screen. It closes Chrome and Xvfb before returning the result. Smoke uses independent displays (:101–:103), CDP ports (19331–19333), profiles, locks and screenshots. An interactive Chrome window can remain open throughout its lane's smoke run.

```bash
set -euo pipefail
mkdir -p "$RUNNER_TEMP/lane-results"
pids=()
for lane in api frontend acceptance; do
  sudo -n -u "rentsay-$lane" /usr/local/bin/rentsay-lane-desktop smoke >"$RUNNER_TEMP/lane-results/$lane.json" &
  pids+=("$!")
done
for pid in "${pids[@]}"; do wait "$pid"; done
for lane in api frontend acceptance; do
  sudo -n -u "rentsay-$lane" /usr/local/bin/rentsay-lane-desktop artifact >"$RUNNER_TEMP/lane-results/$lane.png"
done
```

Run `sudo bash deploy/qa/lanes/verify.sh` on an idle QA host for concurrent input checks and all six directed cross-lane denial checks. The runner's additional sudoers entry grants the two fixed smoke/artifact commands as lane users. The QA runner retains its separate pre-existing Docker privilege for disposable CI services.

## Installation and budgets

From a trusted copy on the host, use `sudo bash deploy/qa/lanes/install.sh qa` or `sudo bash deploy/qa/lanes/install.sh live`. The installer configures lane users, systemd units, metadata blocking and budgets. It is safe to rerun during an active terminal session. Only QA installs the desktop toolchain. The production session cgroups limit each lane to 192 MiB, 20% of one CPU and 96 tasks. QA allows 700 MiB, 60% of one CPU and 384 tasks per lane. Chrome uses its normal sandbox. The systemd shells restrict access to production data, the Docker socket and cloud metadata. When the GCE DNS resolver shares the metadata address, lane users may reach just its TCP/UDP DNS port 53. Rules reload atomically within the lane-specific firewall chain. The QA runner's registration and working directory are private to its own identity.

Deployment verification found six independent Bash sessions in their correct working directories. Concurrent QA captures were 31,759, 32,656 and 32,577 bytes for API, frontend and acceptance. The API and acceptance CDP listeners bound to 127.0.0.1. Direct access from a different lane to those CDP ports, X displays and tmux sockets was denied. All three live users were denied Docker access, sudo, production runtime credentials and cloud metadata.

To launch a background command in a lane’s real terminal, recover its exit status after disconnecting, or run the read-only browser check on QA, use the [detached agent job guide](detached-agent-jobs.md).

A second QA run kept an interactive Chrome instance open while all three smoke displays worked concurrently. It preserved the interactive browser ID, produced three fresh screenshots and released ports 19331–19333. Both hosts resolved public DNS for all lane users and denied HTTP access to the metadata service.
