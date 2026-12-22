#!/bin/sh
# Run a script on a fresh macOS machine and print its output:
#   test/macos.sh [-s shell] [-H home] [-a arch] [-b branch] [--ssh] script-file|-
# See test/remote.sh for the options, and "Testing on Windows and macOS" in README.md.
exec "$(dirname "$0")/remote.sh" -o macos "$@"
