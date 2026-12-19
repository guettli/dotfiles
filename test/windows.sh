#!/bin/sh
# Run a script on a fresh Windows machine (a GitHub Actions windows-latest
# runner, workflow .github/workflows/windows.yml) and print its output.
#
#   test/windows.sh [-s git-bash|msys2|pwsh] [-H windows|default] [-b branch] [--ssh] script-file
#   echo 'dotfiles version' | test/windows.sh -
#
# -s        shell (default git-bash)
# -H        MSYS2 HOME: windows (default, doctor's db_home fix) or default (/home/<user>)
# -b        branch to run on (default: the current one; it must be pushed).
#           $DOTFILES_REF in the script is its commit, so
#           `mise use -g go "go:github.com/guettli/dotfiles@$DOTFILES_REF"` installs it.
# --ssh     afterwards open an SSH session (tmate) for you: the run log shows
#           the ssh command. Only the one who started the run can connect.
#
# Needs gh, authenticated for guettli/dotfiles with permission to run workflows.
# Exit code: 0 if the script succeeded.
set -eu

shell=git-bash
home=windows
branch=$(git rev-parse --abbrev-ref HEAD)
ssh=false
while [ $# -gt 0 ]; do
    case $1 in
    -s) shell=$2; shift 2 ;;
    -H) home=$2; shift 2 ;;
    -b) branch=$2; shift 2 ;;
    --ssh) ssh=true; shift ;;
    -h | --help) sed -n '2,18p' "$0"; exit 0 ;;
    -) break ;;
    -*) echo "unknown option $1" >&2; exit 2 ;;
    *) break ;;
    esac
done
if [ $# -ne 1 ]; then
    echo "usage: $0 [-s shell] [-H home] [-b branch] [--ssh] script-file|-" >&2
    exit 2
fi
script=$(cat "$1")

if [ "$(git rev-parse "$branch")" != "$(git rev-parse "origin/$branch" 2>/dev/null)" ]; then
    echo "⚠️  $branch is not pushed as it is here: the run uses origin/$branch" >&2
fi

id="id-$(date +%s)-$$"
gh workflow run windows.yml --ref "$branch" -f shell="$shell" -f msys2-home="$home" \
    -f ssh="$ssh" -f id="$id" -f script="$script" >/dev/null

# Find the run by the id in its name.
run=
i=0
while [ -z "$run" ]; do
    i=$((i + 1))
    if [ $i -gt 30 ]; then
        echo "❌ run $id did not show up" >&2
        exit 1
    fi
    sleep 3
    run=$(gh run list --workflow windows.yml --limit 20 --json databaseId,displayTitle \
        -q ".[] | select(.displayTitle | endswith(\"$id\")) | .databaseId")
done
url=$(gh run view "$run" --json url -q .url)
echo "▶️  $url" >&2

if [ "$ssh" = true ]; then
    # The ssh command shows up in the log of the running step.
    echo "Waiting for the SSH session (the step's log prints the ssh command)..." >&2
    echo "Open $url and the step 'SSH session (tmate)'." >&2
fi

gh run watch "$run" --exit-status >/dev/null 2>&1 && ok=1 || ok=
# The script's output, without the job/step/timestamp columns.
gh run view "$run" --log 2>/dev/null | awk -F'\t' '$2 == "script" { sub(/^[^ ]* /, "", $3); print $3 }'
if [ -z "$ok" ]; then
    echo "❌ run failed: $url" >&2
    gh run view "$run" --log-failed 2>/dev/null | awk -F'\t' '$2 != "script"' | tail -20 >&2
    exit 1
fi
echo "✅ $url" >&2
