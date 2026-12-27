# Notes for agents

- dotfiles is now shellenv (merge step 7, see guettli/shellenv's AGENTS.md):
  every command installs shellenv with mise and runs it (`shellenv.go`).
  The sandbox fleet runs `go run github.com/guettli/dotfiles@latest apply`
  non-interactively, so this goes live on merge.
- Build and test: `go test ./...`. The end-to-end test is `test/e2e.sh` (CI
  runs it on Linux, macOS and Windows, see `.github/workflows/ci.yml`).
- **Windows and macOS:** you can run commands on a real Windows (Git Bash,
  MSYS2 UCRT64, PowerShell) with `test/windows.sh`, and on a real Mac (bash
  3.2, zsh; a fresh HOME like a new Mac; Apple Silicon or Intel) with `test/macos.sh`, see "Testing on
  Windows and macOS" in README.md. Use them to reproduce bug reports and to
  check Windows or macOS changes before merging.
- Code style: early return, avoid `else`. GitHub Actions are pinned by digest.
- Every merge to main is released automatically with the next patch version.
