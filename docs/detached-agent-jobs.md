# Run a command in an agent’s tmux session

Both pilot VMs have persistent `api`, `frontend` and `acceptance` tmux sessions under their respective Linux accounts. An operator can launch a job from an IAP SSH connection and disconnect immediately. The command runs with the lane account’s permissions in a fresh tmux window rooted in its workspace. Its terminal and output log remain observable while the command is running. The private result and transcript remain on disk after the window closes.

On the VM, choose the account for the work and capture the returned job ID.

```bash
job=$(sudo -n -H -u rentsay-frontend /usr/local/bin/rentsay-lane-job start -- python3 -V)
sudo -n -H -u rentsay-frontend /usr/local/bin/rentsay-lane-job status "$job"
sudo -n -H -u rentsay-frontend /usr/local/bin/rentsay-lane-job log "$job"
```

Use `rentsay-lane-job list` as that account to recover the ID in a new SSH session. Use `rentsay-lane attach frontend` to open the live session and select the window named `job-<first eight ID characters>`. Arguments following `--` reach the program as separate arguments. For a shell pipeline, explicitly launch `bash -c` and pass the script as one argument.

Each job owns a private directory at `~/.local/state/rentsay/jobs/<id>/`. `status.json` records the queue time, start time, pane, finish time and child exit code. `output.log` contains the combined terminal transcript. The child can write additional artifacts to `$RENTSAY_JOB_DIR`. The transcript includes the command line, so supply only arguments appropriate for retention. The worker does not copy operator credentials or SSH environment variables into the lane.

An SSH disconnect leaves the running job intact. A reboot or a stopped lane service terminates its processes. On reconnect, `status` reports an interruption when the worker disappeared before writing a completion record. The completed transcript and artifacts persist on the VM disk. Start a new job for a retry.

## Browser check from the frontend account

On `rentsay-qa`, start the frontend account’s private Chrome display, then launch the read-only Jackson Park House check as a separate detached job.

```bash
sudo -n -H -u rentsay-frontend rentsay-lane-desktop start
job=$(sudo -n -H -u rentsay-frontend rentsay-lane-job start -- /usr/local/lib/rentsay-lanes/check-property.py)
sudo -n -H -u rentsay-frontend rentsay-lane-job status "$job"
sudo -n -H -u rentsay-frontend rentsay-lane-job log "$job"
```

After the job reports `finished`, stop the display with `sudo -n -H -u rentsay-frontend rentsay-lane-desktop stop`. The browser check verifies the public address, four attribution links and shared laundry, then saves `property.png` in the job directory. It opens a temporary tab in that account’s Chrome, closes its own tab and needs no RentSay login, API key or upstream source credentials. [Live property](https://rentsay.com/properties/105141) · [Official property record](https://www.seattlehousing.org/housing/sha-housing/property/jackson-park-house)

The installation regression check in `deploy/qa/lanes/test-job.py` launches successful and failing commands, confirms all three standard streams use the TTY, verifies literal argument boundaries and checks private log permissions. Run it as each target lane account on the provisioned machine.
