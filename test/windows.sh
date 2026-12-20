#!/bin/sh
# Run a script on a fresh Windows machine and print its output:
#   test/windows.sh [-s shell] [-H home] [-b branch] [--ssh] script-file|-
# See test/remote.sh for the options, and "Testing on Windows and macOS" in README.md.
exec "$(dirname "$0")/remote.sh" -o windows "$@"
