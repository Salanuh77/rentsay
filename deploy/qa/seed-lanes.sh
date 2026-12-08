#!/usr/bin/env bash
# Supply a git bundle built from main, and a commit SHA verified against GitHub.
set -euo pipefail
bundle=${1:?Supply a main-branch Git bundle}
head=${2:?Supply the expected release SHA}
[[ "$(id -u)" == 0 && "$head" =~ ^[a-f0-9]{40}$ ]]
destination=/var/lib/rentsay-lanes
getent group rentsay-source >/dev/null || groupadd --system rentsay-source
install -d -m 0750 -g rentsay-source "$destination"
exec 9>"$destination/publish.lock"
flock 9
install -m 0440 -g rentsay-source "$bundle" "$destination/main.incoming.bundle"
advertised=$(git bundle list-heads "$destination/main.incoming.bundle" refs/heads/main | awk '{print $1}')
[[ "$advertised" == "$head" ]] || { echo "Release bundle SHA mismatch" >&2; exit 1; }
mv -f "$destination/main.incoming.bundle" "$destination/main.bundle"
for lane in api frontend acceptance; do
    account=rentsay-$lane
    usermod -aG rentsay-source "$account"
    home=$(getent passwd "$account" | cut -d: -f6)
    [[ "$home" == "/home/$account" ]]
    folder=$home/workspace
    if [[ ! -d "$folder/.git" ]]; then
        runuser -u "$account" -- git clone -b main "$destination/main.bundle" "$folder"
        runuser -u "$account" -- git -C "$folder" switch -c "codex/$lane"
    else
        # The operator controls the incoming bundle. Local work stays on its
        # current branch when the lane is dirty, ahead of main or on a task branch.
        as_lane=(runuser -u "$account" -- git -C "$folder")
        "${as_lane[@]}" fetch --no-tags "$destination/main.bundle" refs/heads/main:refs/remotes/origin/main
        branch=$("${as_lane[@]}" branch --show-current)
        if [[ "$branch" == "codex/$lane" && -z "$("${as_lane[@]}" status --porcelain)" ]] &&
           "${as_lane[@]}" merge-base --is-ancestor HEAD "$head"; then
            "${as_lane[@]}" merge --ff-only "$head"
        fi
    fi
    runuser -u "$account" -- git -C "$folder" log -1 --format="$lane %h %s"
done
