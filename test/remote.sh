#!/bin/sh
# Run a script on a fresh Windows or macOS machine (a GitHub Actions runner,
# workflow .github/workflows/windows.yml or macos.yml) and print its output.
# test/windows.sh and test/macos.sh call this with -o.
#
#   test/remote.sh -o windows|macos [-s shell] [-H home] [-a arch] [-b branch] [--ssh] script-file
#   echo 'uname -a' | test/macos.sh -
#
# -o        windows or macos
# -s        shell. Windows: git-bash (default), msys2, pwsh. macOS: bash
#           (default, /bin/bash 3.2), zsh.
# -H        home. Windows, MSYS2 only: windows (default, doctor's db_home fix)
#           or default (/home/<user>). macOS: fresh (default: an empty HOME and
#           only the system PATH, like a new Mac) or runner.
# -a        macOS only: arm64 (default, Apple Silicon) or intel.
# -b        branch to run on (default: the current one; it must be pushed).
#           $DOTFILES_REF in the script is its commit, so
#           `mise use -g go "go:github.com/guettli/dotfiles@$DOTFILES_REF"` installs it.
# --ssh     afterwards open an SSH session (tmate) for you: the run log shows
#           the ssh command. Only the one who started the run can connect.
#
# Needs gh, authenticated for guettli/dotfiles with permission to run workflows.
# Exit code: 0 if the script succeeded.
set -eu

usage() {
    echo "usage: $0 -o windows|macos [-s shell] [-H home] [-a arch] [-b branch] [--ssh] script-file|-" >&2
    exit 2
}

os=
shell=
home=
arch=
branch=$(git rev-parse --abbrev-ref HEAD)
ssh=false
while [ $# -gt 0 ]; do
    case $1 in
    -o | -s | -H | -a | -b) [ $# -ge 2 ] || usage ;;
    esac
    case $1 in
    -o)
        # test/windows.sh and test/macos.sh set it.
        if [ -n "$os" ]; then echo "-o given twice" >&2; exit 2; fi
        os=$2; shift 2 ;;
    -s) shell=$2; shift 2 ;;
    -H) home=$2; shift 2 ;;
    -a) arch=$2; shift 2 ;;
    -b) branch=$2; shift 2 ;;
    --ssh) ssh=true; shift ;;
    -h | --help) sed -n '2,23p' "$0"; exit 0 ;;
    -) break ;;
    -*) echo "unknown option $1" >&2; exit 2 ;;
    *) break ;;
    esac
done
# Check the choices here: GitHub would only answer with an HTTP 422.
choice() { # name value choices...
    n=$1 v=$2
    shift 2
    for c; do [ "$v" = "$c" ] && return; done
    echo "$os: $n must be one of: $*" >&2
    exit 2
}
case $os in
windows)
    choice -s "${shell:=git-bash}" git-bash msys2 pwsh
    choice -H "${home:=windows}" windows default
    if [ -n "$arch" ]; then echo "windows: no -a" >&2; exit 2; fi
    set -- "$@" -- -f shell="$shell" -f msys2-home="$home"
    ;;
macos)
    choice -s "${shell:=bash}" bash zsh
    choice -H "${home:=fresh}" fresh runner
    choice -a "${arch:=arm64}" arm64 intel
    set -- "$@" -- -f shell="$shell" -f home="$home" -f arch="$arch"
    ;;
*) usage ;;
esac
# "$@" is now: script-file -- workflow inputs.
if [ "$2" != -- ]; then usage; fi
script=$(cat "$1")
shift 2
workflow=$os.yml

if [ "$(git rev-parse "$branch")" != "$(git rev-parse "origin/$branch" 2>/dev/null)" ]; then
    echo "⚠️  $branch is not pushed as it is here: the run uses origin/$branch" >&2
fi

id="id-$(date +%s)-$$"
gh workflow run "$workflow" --ref "$branch" "$@" -f ssh="$ssh" -f id="$id" -f script="$script" >/dev/null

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
    run=$(gh run list --workflow "$workflow" --limit 20 --json databaseId,displayTitle \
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
# The log is ready a little after the run.
log=
i=0
while [ -z "$log" ] && [ $i -lt 10 ]; do
    i=$((i + 1))
    log=$(gh run view "$run" --log 2>/dev/null) || sleep 3
done
# The script's output is between the markers the workflow prints; each log
# line is "job<TAB>step<TAB>timestamp text".
out=$(printf '%s\n' "$log" | awk '
    { sub(/^[^\t]*\t[^\t]*\t[^ ]* /, "") }
    $0 == "@@@ remote.sh end" { on = 0 }
    on { print }
    $0 == "@@@ remote.sh begin" { on = 1 }')
printf '%s\n' "$out"
if [ -z "$ok" ]; then
    echo "❌ run failed: $url" >&2
    if ! printf '%s\n' "$log" | grep -q '@@@ remote.sh end'; then
        # The script didn't run (or didn't end): show the job's last lines.
        printf '%s\n' "$log" | grep -v 'Post job cleanup' | cut -f3- | tail -30 >&2
    fi
    exit 1
fi
echo "✅ $url" >&2
