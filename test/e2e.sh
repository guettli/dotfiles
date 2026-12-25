#!/bin/sh
# End to end test on a fresh machine (CI runs it in Ubuntu and Fedora
# containers, on macOS, and on Windows in Git Bash and MSYS2). It installs
# like the README says: mise first, then dotfiles with `mise use -g go go:github.com/guettli/dotfiles@<ref>`.
# DOTFILES_REF: the commit to install (it must be pushed to GitHub).
# E2E_SHELL: bash or zsh, passed to init; unset: init detects the shell from
# the login shell, which must then be bash (root in a container, the macOS
# runner).
set -eux

: "${DOTFILES_REF:?set DOTFILES_REF to a commit pushed to GitHub}"
sh="${E2E_SHELL:-bash}"
rc="$HOME/.${sh}rc"
cd "$(dirname "$0")/.."

printf '# my old rc file\nalias old=yes\n' >"$rc"

# A new terminal starts with this PATH: no mise shims or ~/.local/bin, the
# shell config adds them (on Windows mise.exe is on it, like after winget).
term_path=$PATH

# Fresh install, non-interactive: mise, then dotfiles.
case "$(uname -s)" in
MINGW* | MSYS*)
    # mise.run has no Windows build: CI installs mise.exe first (like winget).
    windows=1
    mise_data="$(cygpath -u "$LOCALAPPDATA")/mise"
    ;;
*)
    windows=
    mise_data="$HOME/.local/share/mise"
    curl -fsSL https://mise.run | sh
    ;;
esac
export PATH="$HOME/.local/bin:$PATH"
mise use -g go "go:github.com/guettli/dotfiles@$DOTFILES_REF"
set -- --name "CI User" --email ci@example.com
if [ -n "${E2E_SHELL:-}" ]; then set -- "$@" --shell "$E2E_SHELL"; fi
mise exec -- dotfiles init "$@" </dev/null
mise exec -- dotfiles apply </dev/null
# Like a new terminal, where the shell config activates mise.
export PATH="$mise_data/shims:$PATH"

grep -q "shell = \"$sh\"" "$HOME/.config/dotfiles/config.toml"
# apply downloaded the zsh plugins: the first terminal doesn't clone them.
if [ "$sh" = zsh ]; then test -s "$HOME/.config/zsh/plugins.zsh"; fi
# bash is always configured; zsh only when chosen.
test -e "$HOME/.bashrc"
if [ "$sh" = bash ]; then test ! -e "$HOME/.zshrc"; fi
if [ -n "$windows" ]; then
    # The drive is a directory of the backup: C:\Users\me -> backup\C\Users\me.
    grep -q 'alias old=yes' "$HOME/.local/state/dotfiles/backup/$(cygpath -m "$rc" | sed 's/://')"
    # No tmux on Windows, so no config for it.
    test ! -e "$HOME/.tmux.conf"
else
    grep -q 'alias old=yes' "$HOME/.local/state/dotfiles/backup$rc"
fi

# The new interactive shell has the tools, from mise's activation
# (installs/), not only from the shims on this PATH.
tools="dotfiles starship atuin fzf micro rg fd prek"
newshell="-ic"
# Windows terminals (MSYS2, Git Bash) and macOS Terminal start login shells:
# ~/.bash_profile.
mac=
if [ "$(uname)" = Darwin ]; then mac=1; fi
if [ -n "$windows$mac" ]; then newshell="-lic"; fi
PATH=$term_path "$sh" "$newshell" "command -v $tools && alias ll && command -v starship | grep -q /installs/" </dev/null
# They run (a binary built for a newer glibc fails here).
for t in starship atuin fzf micro rg fd prek; do
    PATH=$term_path "$sh" "$newshell" "$t --version" </dev/null >/dev/null || { echo "$t does not run"; exit 1; }
done
# ... and starship (the prompt) and atuin (Ctrl-R) are set up in it, not
# only on PATH: their init exports these (not inherited from the terminal
# the test runs in).
PATH=$term_path env -u STARSHIP_SHELL -u ATUIN_SESSION -u ATUIN_SHLVL \
    "$sh" "$newshell" 'test -n "$STARSHIP_SHELL" && test -n "$ATUIN_SESSION"' </dev/null

# A second apply changes nothing.
dotfiles apply </dev/null | tee "$HOME/apply2.log"
# (Generated completions may come only now: the first kubectl start can take
# longer than apply waits, e.g. on a fresh Windows runner.)
if grep '✅ Applied' "$HOME/apply2.log" | grep -v completions; then exit 1; fi

# The "tools installed" check recognizes dotfiles' own mise config in the
# path mise reports (on Windows with other slashes or case). With mise's go,
# but not in this directory: the repo's mise.toml is not trusted.
go=$(cd "$HOME" && mise which go)
DOTFILES_LIVE_MISE=1 "$go" test -count=1 -v -run 'TestMiseSourcePathLive$' .

# An installer appends to the rc file: apply moves it to ~/.<shell>rc.local.
echo 'export FROM_INSTALLER=1' >>"$rc"
dotfiles apply </dev/null
grep -q FROM_INSTALLER "$rc.local"
if grep -q FROM_INSTALLER "$rc"; then exit 1; fi
test "$(PATH=$term_path "$sh" "$newshell" 'echo $FROM_INSTALLER' </dev/null 2>/dev/null | tail -n1)" = 1

# git uses the configured identity.
test "$(git config user.email)" = ci@example.com

# Installed with mise: doctor has nothing to say about how ...
if dotfiles doctor | grep 'install.sh'; then exit 1; fi
# ... but reports a program left over from the former install.sh.
mkdir -p "$HOME/.local/bin"
cp "$(mise which dotfiles)" "$HOME/.local/bin/dotfiles"
dotfiles doctor | grep -q 'left over from the former install.sh'
rm "$HOME/.local/bin/dotfiles"
dotfiles tips >/dev/null

# Uninstall restores the old rc file.
dotfiles uninstall --yes
grep -q 'alias old=yes' "$rc"
test ! -e "$HOME/.config/shell/common.sh"
test ! -e "$HOME/.config/git/config"
# ... and the ~/.bash_profile apply created on Windows and macOS.
if [ -n "$windows$mac" ]; then test ! -e "$HOME/.bash_profile"; fi
echo "e2e OK"
