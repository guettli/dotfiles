# dotfiles is now shellenv

dotfiles moved to **[shellenv](https://github.com/guettli/shellenv)** (docs:
<https://guettli.github.io/shellenv/>). This repository will be archived.

Already set up with dotfiles? Run it once more:

```bash
dotfiles update     # or: dotfiles apply
```

This last version of dotfiles installs shellenv with [mise](https://mise.jdx.dev/) and runs
`shellenv apply`, which takes over: it imports your name, email, profile and orgs from
`~/.config/dotfiles/config.toml`, removes the files dotfiles wrote and the dotfiles program,
and keeps `~/.bashrc.local` and `~/.config/shell/local.sh` working. From then on, use
`shellenv` instead of `dotfiles` (`shellenv update`, `shellenv doctor`, `shellenv uninstall`).
dotfiles set up zsh for you? shellenv sets up bash only.

`dotfiles diff`, `doctor` and `tips` run the same shellenv command. `go run
github.com/guettli/dotfiles@latest apply` keeps working and runs `shellenv apply`.

New here? Install shellenv, see its [README](https://github.com/guettli/shellenv#readme):

```bash
curl -fsSL https://raw.githubusercontent.com/guettli/shellenv/main/install.sh | sh
```

## Developing

`go test ./...`; the end-to-end test is [`test/e2e.sh`](test/e2e.sh): dotfiles on a fresh
machine and on one set up with the last dotfiles release before the switch ends with shellenv
set up and dotfiles gone.

### Testing on Windows and macOS

No Windows machine or Mac needed: `test/windows.sh` and `test/macos.sh` run a script on a
fresh one (a GitHub Actions runner, workflow [`windows.yml`](.github/workflows/windows.yml)
or [`macos.yml`](.github/workflows/macos.yml)) and print its output. `$DOTFILES_REF` is the
commit of the branch, which must be pushed.

```bash
cat >/tmp/try.sh <<'SH'
set -eux
mise use -g go "go:github.com/guettli/dotfiles@$DOTFILES_REF"
mise exec -- dotfiles apply </dev/null
SH
test/windows.sh /tmp/try.sh                    # Git Bash
test/windows.sh -s msys2 /tmp/try.sh           # MSYS2 UCRT64, HOME = Windows home
test/windows.sh --ssh /tmp/try.sh              # then an SSH session (tmate) for you
test/macos.sh /tmp/try.sh                      # a fresh Mac (install mise first: curl -fsSL https://mise.run | sh)
```

See `test/remote.sh` for the options.
