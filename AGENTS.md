# Notes for agents

- Build and test: `go test ./...`. The end-to-end test is `test/e2e.sh` (CI
  runs it on Linux, macOS and Windows, see `.github/workflows/ci.yml`).
- **Windows:** you can run commands on a real Windows (Git Bash, MSYS2 UCRT64,
  PowerShell) with `test/windows.sh`, see "Testing on Windows" in README.md.
  Use it to reproduce Windows bug reports and to check Windows changes before
  merging.
- Code style: early return, avoid `else`. GitHub Actions are pinned by digest.
- Every merge to main is released automatically with the next patch version.
