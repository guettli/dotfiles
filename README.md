# dotfiles

A good default shell environment for Linux, macOS and Windows (Git Bash, MSYS2), installed with a
few commands.

You get:

- **Ctrl-R** searches every command you ever typed ([Atuin](https://github.com/atuinsh/atuin))
- **a prompt that shows** the git branch, changes and Kubernetes context ([Starship](https://starship.rs/))
- **Tab completion with a menu**, and `**<Tab>` fuzzy file search ([fzf](https://github.com/junegunn/fzf))
- **`z proj`** jumps to `~/projects` ([zoxide](https://github.com/ajeetdsouza/zoxide))
- **friendly tools:** `micro` (an editor where Ctrl-S saves), `lazygit`, `bat`, `eza`,
  `rg`, `fd`, `tldr`
- **git set up for you:** your name and email, a separate work email for your company's
  repositories, and `prek` pre-commit hooks

It changes only your user account. It needs no root and no `sudo`, and you can undo it with
`dotfiles uninstall` (then `mise unuse -g github:guettli/dotfiles`, or
`go:github.com/guettli/dotfiles` if you installed it that way).

## Install

**1. Install [mise](https://mise.jdx.dev/)**, if you don't have it yet:

```bash
curl https://mise.run | sh
export PATH="$HOME/.local/bin:$PATH"   # only for this terminal; dotfiles sets it up for new ones
```

Other ways (Homebrew, apt, dnf, ...): [mise: Installing](https://mise.jdx.dev/installing-mise.html).
On Windows, see [Windows](#windows): the `mise.run` script doesn't support Windows.

**2. Install dotfiles:**

```bash
mise use -g github:guettli/dotfiles
mise exec -- dotfiles apply   # asks for your name and email first
```

Without questions, e.g. for a script: `mise exec -- dotfiles init --name "Jane Doe" --email
jane@example.com` before `apply`.

mise downloads the release binary for your system from GitHub. You need `curl`, and `git`
(dotfiles configures it and clones with it). `mise exec --` is only needed in this terminal:
the new shell config activates mise. Open a new terminal afterwards, and run:

```bash
dotfiles tips     # what the new shell can do
dotfiles doctor   # check the setup; it prints the command for each problem it finds
```

mise installs only releases older than a day, so on the day of a release, `apply` says a
newer version is available: `dotfiles update` gets it.

On Ubuntu, `sudo apt-get install bash-completion` gives you completion for more commands;
`dotfiles doctor` tells you if it is missing.

**Installed with the former `install.sh`?** It put the program into `~/.local/bin`, and
`dotfiles update` keeps it working. To switch to mise (`dotfiles doctor` shows this too):

```bash
mise use -g github:guettli/dotfiles
rm ~/.local/bin/dotfiles
```

**Installed with `mise use -g go go:github.com/guettli/dotfiles`?** mise built it with Go.
`dotfiles update` keeps it working; to switch to the prebuilt release (`dotfiles doctor`
shows this too):

```bash
mise use -g github:guettli/dotfiles
mise unuse -g go:github.com/guettli/dotfiles
dotfiles update   # mise use installs only releases older than a day
mise unuse -g go  # only if you don't use Go yourself
```

### Windows

dotfiles sets up bash in Git Bash or [MSYS2](https://www.msys2.org/) (zsh only in MSYS2:
`pacman -S zsh`), not PowerShell or cmd. On Windows, bash is not a single program mise could
install: it needs the MSYS2 runtime, the Unix tools and a terminal, which Git for Windows
(Git Bash, with git) and MSYS2 bring. mise installs neither bash nor git. Install Git for
Windows and mise in PowerShell:

```powershell
winget install Git.Git
winget install jdx.mise
```

**MSYS2 only:** run these in an MSYS2 terminal. The first lets MSYS2 find the programs winget
installed. The second makes your Windows home (`C:\Users\<you>`) your HOME, where dotfiles writes.
Copy what you need from the old HOME (`/home/<you>`: `.ssh`, `.bash_history`, ...) over to it.

```bash
setx MSYS2_PATH_TYPE inherit
sed -i 's/^db_home:.*/db_home: windows/' /etc/nsswitch.conf
```

Then open a new Git Bash, MSYS2 or PowerShell window from the Start menu (one started from an
old window may not see the new settings) and continue with step 2 above. Afterwards, use Git
Bash or MSYS2. `apply` also writes a
`~/.bash_profile`, because Git Bash and MSYS2 terminals start login shells. tmux is not
installed (it has no Windows build).

### Try it first

Try it in a throwaway container. It does not touch your machine:

```bash
docker run --rm -it ubuntu:24.04 bash -c \
  'apt-get update && apt-get install -y curl git && curl -fsSL https://mise.run | sh &&
   export PATH=$HOME/.local/bin:$PATH && mise use -g github:guettli/dotfiles &&
   mise exec -- dotfiles apply && exec bash'
```

## Commands

| Command | What it does |
| --- | --- |
| `dotfiles init` | Create `~/.config/dotfiles/config.toml` (asks for name and email) |
| `dotfiles diff` | Show what `apply` would change |
| `dotfiles apply` | Install the tools and write the config files |
| `dotfiles doctor` | Check the setup and show how to fix problems |
| `dotfiles tips` | Show what the new shell can do |
| `dotfiles update` | Update dotfiles itself (with mise when mise installed it), then apply. Use it instead of `mise upgrade`, which by default skips releases younger than a day (mise's `minimum_release_age`) |
| `dotfiles uninstall` | Remove the managed files and restore the ones from before |

## Your own changes

Do not edit `~/.bashrc` or the other managed files: they start with `# DO NOT EDIT`, and the
next `apply` stops if they were edited. Put your own settings here instead. dotfiles never
touches these files:

| File | For |
| --- | --- |
| `~/.bashrc.local` | bash: aliases, exports, ... |
| `~/.zshrc.local` | zsh |
| `~/.config/shell/local.sh` | both bash and zsh |
| `~/.gitconfig` | git (wins over the managed git settings) |
| `mise use -g <tool>` | extra tools, e.g. `mise use -g node` |

Installers like conda, nvm or sdkman append lines to `~/.bashrc`. The next `apply` moves those
lines to `~/.bashrc.local` (or `~/.zshrc.local`), so they keep working.

When you first install, your old `~/.bashrc` is saved to
`~/.local/state/dotfiles/backup/` and `apply` prints the exact path. Copy what you need from it
to `~/.bashrc.local`.

## Configuration

`~/.config/dotfiles/config.toml` (written by `dotfiles init`):

```toml
name           = "Your Name"
personal_email = "you@example.com"
shell          = "bash"  # or "zsh"

# Optional: repositories of this organization use the work email.
[[orgs]]
url   = "github.com/your-company"
email = "you@your-company.com"
```

- **`shell`**: `bash` is the default. With `zsh` you also get `~/.zshrc` with
  autosuggestions and syntax highlighting (via [antidote](https://github.com/mattmc3/antidote)).
  If you leave it out, it is `zsh` when zsh is your login shell, otherwise `bash`.
- **`orgs`**: `apply` writes a `~/.gitconfig-org-<name>` for each org, so repositories under that
  org use the matching git email.
- **`profile`**: adds personal settings from
  [`templates/profiles/<name>/`](templates/profiles): `shell.sh` (sourced by the shell),
  `gitconfig`, `direnv.toml` and `mise.toml`. Example: `profile = "guettli"`.

## What gets installed

| Tool | Purpose |
| --- | --- |
| [mise](https://mise.jdx.dev/) | Installs and updates all the tools below |
| [Starship](https://starship.rs/) | Prompt |
| [Atuin](https://github.com/atuinsh/atuin) | Shell history search (Ctrl-R). History stays on your machine unless you run `atuin login`. Not on Intel Macs (no build): Ctrl-R is fzf's history search there |
| [direnv](https://direnv.net/) | Per-project environment variables (`.envrc`, needs `direnv allow`) |
| [fzf](https://github.com/junegunn/fzf) | Fuzzy finder |
| [zoxide](https://github.com/ajeetdsouza/zoxide) | `z <dir>`: jump to directories |
| [micro](https://micro-editor.github.io/) | Simple terminal editor, the default `$EDITOR` |
| [lazygit](https://github.com/jesseduffield/lazygit) | Git in the terminal |
| [bat](https://github.com/sharkdp/bat), [eza](https://github.com/eza-community/eza) | `cat` and `ls` with colors (eza: Linux only, it has no macOS builds) |
| [ripgrep](https://github.com/BurntSushi/ripgrep), [fd](https://github.com/sharkdp/fd) | Search text and files |
| [tealdeer](https://github.com/tealdeer-rs/tealdeer) | `tldr <command>`: short examples |
| [prek](https://github.com/j178/prek) | Runs `.pre-commit-config.yaml` hooks on commit |
| [tmux](https://github.com/tmux/tmux) | Terminal multiplexer (not on Windows) |

The base tools are declared in [`templates/mise/dotfiles.toml`](templates/mise/dotfiles.toml),
which `apply` deploys to `~/.config/mise/conf.d/dotfiles.toml` before it runs `mise install`.
Your own tools (`mise use -g`) go to `~/.config/mise/config.toml`, which dotfiles never touches.

The versions are pinned. [Renovate](renovate.json5) opens a weekly PR when new versions are out,
at least 14 days old. Every merge to main is released, and `dotfiles update` brings the new
versions to your machine.

### kubectl completion

If `kubectl` is installed (dotfiles doesn't install it), `apply` saves its completion script in
`~/.cache/dotfiles/completions/` and the shell loads it at startup, so `kubectl <Tab>` and the
alias `k <Tab>` complete. Loading the saved script takes about 10 ms; generating it takes
`kubectl` about 150 ms, too slow for every new terminal. After installing or upgrading kubectl,
run `dotfiles apply` (`dotfiles doctor` tells you when the file is missing).

## Git

dotfiles manages `~/.config/git/config`. `~/.gitconfig` is yours: git reads both, and settings in
`~/.gitconfig` win. Tools that run `git config --global` (e.g. `gh auth setup-git`) write there, so
they don't collide with `apply`. dotfiles creates an (almost empty) `~/.gitconfig` if it is
missing, because without it `git config --global` would write into the managed file.

Because `~/.gitconfig` wins, `git config --global user.email …` quietly overrides the per-org
emails. `dotfiles doctor` warns about it.

**Hooks.** `core.hooksPath` points to `~/.config/git/hooks`. On commit, the pre-commit hook runs
[prek](https://github.com/j178/prek) if the repository has a `.pre-commit-config.yaml`, and
every commit shows `Committing as: <email>` (as a comment when git opens the editor for a new commit, otherwise in the terminal). git skips a repository's own
`.git/hooks` when `core.hooksPath` is set, so the managed `pre-commit` (in repositories without
a pre-commit config) and `prepare-commit-msg` hooks run the repository's own hook when there is
one. `git lfs install` puts its hooks into `~/.config/git/hooks` next to the managed ones;
dotfiles leaves them alone.

You don't need `prek install` or `pre-commit install`: the global hook already runs prek in
every repository with a `.pre-commit-config.yaml` (or `prek.toml`). Both commands refuse to run
while `core.hooksPath` is set globally, and they are right to: they
would overwrite the shared hooks of all your repositories. If a repository needs its own hooks
anyway, set the hooks path for that repository only; a repository setting wins over the global
one:

```bash
git config --local core.hooksPath .git/hooks   # then: prek install
```

Tests that create git repositories inherit the global setting. Run them with
`GIT_CONFIG_GLOBAL=/dev/null` if they must not.

Older versions managed `~/.gitconfig` itself. `apply` migrates once: the managed part is
removed, and lines appended later (like the `gh` credential helper) are kept. If the managed
part was edited, `apply` stops and asks you to move your settings to the end of the file, or
`--force` moves the file to `~/.gitconfig.bak` (never overwriting an existing `.bak`).

An existing `~/.config/git/config` that dotfiles did not write is an error (move its settings to
`~/.gitconfig`). A non-default `XDG_CONFIG_HOME` is an error too, because git would then not
read `~/.config/git/config`.

## Safety

- `apply` keeps a copy of what it wrote last time (`~/.local/state/dotfiles/installed_cache`).
  If a managed file was edited by hand, `apply` stops and shows the diff instead of overwriting
  it. `--force` overwrites, after saving your version to `~/.local/state/dotfiles/backup/`.
- Files that existed before dotfiles (your old `~/.bashrc`) are moved to the backup directory,
  not deleted. `dotfiles uninstall` restores them. Symlinks (GNU stow) are moved as links, never
  written through.
- The release archives are built by this repository's release workflow on GitHub Actions,
  with [build provenance](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations):
  mise checks it when it installs dotfiles, and `gh attestation verify <archive> --repo
  guettli/dotfiles` shows it. (The workflow runs after CI on main, so the attestation names
  main, not the tag.) `dotfiles update` of an install outside mise checks the release archive against the
  release's `checksums.txt`.

## Without installing

With [Go](https://go.dev/install) and [mise](https://mise.jdx.dev/getting-started.html)
installed, you can run it straight from GitHub:

```bash
go run github.com/guettli/dotfiles@latest diff
go run github.com/guettli/dotfiles@latest apply
```

## Developing

I tried [chezmoi](https://www.chezmoi.io/) and
[home-manager](https://github.com/nix-community/home-manager), but these tools felt too
complicated. This small Go program embeds the files in [`templates/`](templates) with
`go:embed`.

```bash
git clone git@github.com:guettli/dotfiles.git
cd dotfiles
# edit templates/ or the Go code
go test ./...
go run . diff
go run . apply
```

`test/e2e.sh` installs mise and then the pushed commit into a fresh machine, as the
[Install](#install) section says, but built with Go (`go:github.com/guettli/dotfiles@<commit>`),
because a commit has no release binaries. CI runs it in Ubuntu and Fedora containers, on Apple Silicon and Intel
Macs, and on Windows in Git Bash and MSYS2 UCRT64. Every push to main is released: it gets the next
patch version, [GoReleaser](https://goreleaser.com/) builds the binaries, and CI installs them
with `mise use -g github:guettli/dotfiles@<version>` on Linux, macOS and Windows. Push a `v*`
tag yourself for a minor or major version.

### Testing on Windows and macOS

No Windows machine or Mac needed: `test/windows.sh` and `test/macos.sh` run a script on a
fresh one (a GitHub Actions runner, workflow [`windows.yml`](.github/workflows/windows.yml)
or [`macos.yml`](.github/workflows/macos.yml)) and print its output. `$DOTFILES_REF` is the
commit of the branch, which must be pushed.

```bash
cat >/tmp/try.sh <<'SH'
set -eux
mise use -g go "go:github.com/guettli/dotfiles@$DOTFILES_REF"
mise exec -- dotfiles init --name "Test User" --email test@example.com --shell bash
mise exec -- dotfiles apply </dev/null
mise exec -- dotfiles doctor
SH
test/windows.sh /tmp/try.sh                    # Git Bash
test/windows.sh -s msys2 /tmp/try.sh           # MSYS2 UCRT64, HOME = Windows home
test/windows.sh -s msys2 -H default /tmp/try.sh  # MSYS2 as installed: HOME=/home/<user>
test/windows.sh -s pwsh script.ps1             # PowerShell
test/windows.sh --ssh /tmp/try.sh              # then an SSH session (tmate) for you

cat >/tmp/mac.sh <<'SH'
set -eux
curl -fsSL https://mise.run | sh
export PATH="$HOME/.local/bin:$PATH"
mise use -g go "go:github.com/guettli/dotfiles@$DOTFILES_REF"
mise exec -- dotfiles init --name "Test User" --email test@example.com
mise exec -- dotfiles apply </dev/null
zsh -lic 'dotfiles doctor'   # like a new Terminal window
SH
test/macos.sh -s zsh /tmp/mac.sh               # login shell /bin/zsh, like a new Mac
test/macos.sh /tmp/mac.sh                      # login shell /bin/bash (3.2)
test/macos.sh -H runner /tmp/mac.sh            # the runner's HOME and environment (Homebrew, ...)
test/macos.sh -a intel /tmp/mac.sh             # an Intel Mac instead of Apple Silicon
```

**Windows** has `mise.exe` on the PATH (like after `winget install jdx.mise`), Git Bash,
and MSYS2 UCRT64 if you choose it.

**macOS** (Apple Silicon, or Intel with `-a intel`) starts like a new Mac: an empty HOME, only the system PATH and
almost no environment variables, without mise or Homebrew, so install mise first. `-s` runs
the script with `/bin/zsh` or `/bin/bash` and makes it the login shell, which `dotfiles init`
picks the shell from (a new Mac has zsh). A Terminal window starts a login shell:
`zsh -lic '...'` or `bash -lic '...'`. Unlike on a new Mac, the Xcode Command Line Tools are
installed (`git`, `cc`, `make`).

A run takes about 2 to 4 minutes. Each run is a new machine: nothing carries over.
The workflow file must be on the branch: a branch made before it existed can't run it.

With `--ssh`, the log of the step "SSH session (tmate)" shows the `ssh` command.
Only the SSH keys on the GitHub profile of the account `gh` is logged in as get in
(the run fails if it has none). The session ends when you exit the shell, `touch continue`, or
after the job's 90 minute timeout; the script's output is printed after that. On Windows the
shell there is MSYS2 bash (UCRT64 with `-s msys2`), also for Git Bash runs, and a login shell
like a new terminal is `bash -lic '...'` (MSYS2 and Git Bash terminals start login shells). On
macOS it has the runner's HOME, not the fresh one the script had.
