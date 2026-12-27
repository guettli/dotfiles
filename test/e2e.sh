#!/bin/sh
# End to end test: dotfiles switches to shellenv. CI runs it in Ubuntu and
# Fedora containers, on macOS, and on Windows in Git Bash and MSYS2.
# DOTFILES_REF: the commit to test (it must be pushed to GitHub).
# E2E_FROM:
#   fresh     a fresh machine: dotfiles installed with mise like its README
#             said, then `dotfiles init` and `dotfiles apply`
#   existing  a machine set up with the last dotfiles release before the
#             switch (DOTFILES_OLD), then the new one runs like on the sandbox
#             fleet: `go run github.com/guettli/dotfiles@<ref> apply`
# Both end with shellenv installed and set up, dotfiles gone, and a second
# run that changes nothing.
set -eux

: "${DOTFILES_REF:?set DOTFILES_REF to a commit pushed to GitHub}"
from="${E2E_FROM:-fresh}"
old="${DOTFILES_OLD:-0.1.32}"
rc="$HOME/.bashrc"
cd "$HOME"

printf '# my old rc file\nalias old=yes\n' >"$rc"

# A new terminal starts with this PATH: no mise shims or ~/.local/bin, the
# shell config adds them (on Windows mise.exe is on it, like after winget).
term_path=$PATH

windows= mac=
case "$(uname -s)" in
MINGW* | MSYS*)
    # mise.run has no Windows build: CI installs mise.exe first (like winget).
    windows=1
    ;;
*)
    curl -fsSL https://mise.run | sh
    ;;
esac
if [ "$(uname)" = Darwin ]; then mac=1; fi
export PATH="$HOME/.local/bin:$PATH"
# Windows terminals (MSYS2, Git Bash) and macOS Terminal start login shells.
newshell="-ic"
if [ -n "$windows$mac" ]; then newshell="-lic"; fi

# The fleet's way: `go run` of the commit, nothing installed.
go_run_apply() {
    mise exec go@latest -- go run "github.com/guettli/dotfiles@$DOTFILES_REF" apply "$@" </dev/null
}

case "$from" in
fresh)
    mise use -g go "go:github.com/guettli/dotfiles@$DOTFILES_REF"
    mise exec -- dotfiles init --name "CI User" --email ci@example.com </dev/null >"$HOME/apply1.log" 2>&1 ||
        { cat "$HOME/apply1.log"; exit 1; }
    email=ci@example.com
    ;;
existing)
    mkdir -p "$HOME/.config/dotfiles"
    cat >"$HOME/.config/dotfiles/config.toml" <<'EOT'
name = "Dot User"
personal_email = "dot@example.com"
profile = "guettli"
EOT
    mise use -g "github:guettli/dotfiles@$old"
    mise exec -- dotfiles apply </dev/null
    test -f "$HOME/.config/shell/common.sh"
    test -f "$HOME/.config/mise/conf.d/dotfiles.toml"
    grep -q 'Managed by dotfiles' "$rc"
    # Like tc's fleet timer: without --force (DOTFILES_APPLY_FORCE=false).
    go_run_apply >"$HOME/apply1.log" 2>&1 || { cat "$HOME/apply1.log"; exit 1; }
    email=dot@example.com
    ;;
*)
    echo "unknown E2E_FROM $from"
    exit 2
    ;;
esac
cat "$HOME/apply1.log"
grep -q 'dotfiles is now shellenv' "$HOME/apply1.log"
# (On Windows, the running dotfiles program is left for the next run.)
if [ -z "$windows" ] || [ "$from" = existing ]; then grep -q 'Took over from dotfiles' "$HOME/apply1.log"; fi

# A second run changes nothing. On Windows the first could not remove the
# dotfiles program it ran (go: install): this one does, the third is quiet.
runs=1
if [ -n "$windows" ] && [ "$from" = fresh ]; then runs=2; fi
# (existing: with --force, which the fleet may pass: still nothing to do.)
force=
if [ "$from" = existing ]; then force=--force; fi
for i in $(seq "$runs"); do
    go_run_apply $force >"$HOME/again.log" 2>&1 || { cat "$HOME/again.log"; exit 1; }
    cat "$HOME/again.log"
done
grep -q 'dotfiles is now shellenv' "$HOME/again.log"
if grep '✅ Applied\|✅ Added\|✅ Created\|✅ Set\|is yours\|🗑\|Took over\|Installing shellenv' "$HOME/again.log" |
    grep -v completions; then exit 1; fi

# shellenv is installed with mise (as "latest") and set up ...
mise ls github:guettli/shellenv | grep -q latest
head -n1 "$rc" | grep -q '>>> shellenv >>>'
grep -q 'alias old=yes' "$rc"
test "$(git config --global user.email)" = "$email"
if [ "$from" = existing ]; then grep -q 'profile = "guettli"' "$HOME/.config/shellenv/config.toml"; fi
# ... and dotfiles is gone: its program, files and config.
for tool in github:guettli/dotfiles go:github.com/guettli/dotfiles; do
    test "$(mise ls "$tool" -J | tr -d ' \n')" = "[]"
done
for f in .config/shell/common.sh .config/shell/profile.sh .config/mise/conf.d/dotfiles.toml \
    .config/dotfiles .local/bin/dotfiles; do
    if [ -e "$HOME/$f" ]; then echo "~/$f is still there"; exit 1; fi
done

# A new interactive shell has shellenv and the tools, but no dotfiles.
PATH=$term_path bash "$newshell" "command -v shellenv starship atuin fzf micro rg fd prek && alias ll" </dev/null
if PATH=$term_path bash "$newshell" 'command -v dotfiles' </dev/null; then exit 1; fi
PATH=$term_path bash "$newshell" 'shellenv doctor' </dev/null >"$HOME/doctor.log" 2>&1 || true
cat "$HOME/doctor.log"
if grep 'dotfiles' "$HOME/doctor.log"; then exit 1; fi

# The other commands forward to shellenv.
go_run() { mise exec go@latest -- go run "github.com/guettli/dotfiles@$DOTFILES_REF" "$@" </dev/null; }
go_run diff | grep -q 'Diff complete'
go_run tips | grep -q shellenv
go_run uninstall | grep -q 'shellenv uninstall'
echo "e2e OK"
