# Notes for agents

- Build and test: `go test ./...`. The end-to-end test is `test/e2e.sh` (CI
  runs it on Linux, macOS and Windows, see `.github/workflows/ci.yml`).
- **Windows and macOS:** you can run commands on a real Windows (Git Bash,
  MSYS2 UCRT64, PowerShell) with `test/windows.sh`, and on a real Mac (bash
  3.2, zsh; a fresh HOME like a new Mac; Apple Silicon or Intel) with `test/macos.sh`, see "Testing on
  Windows and macOS" in README.md. Use them to reproduce bug reports and to
  check Windows or macOS changes before merging.
- Code style: early return, avoid `else`. GitHub Actions are pinned by digest.
- Every merge to main is released automatically with the next patch version.
