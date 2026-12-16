#!/usr/bin/env bash
# Prints what a failed emulator step needs the reader to see, to stderr, while the emulator is still up: the tail of the emulator's
# own log, what adb sees, and the guest's recent log. Every call is bounded, and nothing here fails the caller.
#
# Usage: scripts/adb-diagnose.sh EMULATOR_DIR
#   EMULATOR_DIR  the OUT_DIR scripts/start-emulator.sh was given; with no emulator.pid in it this prints nothing
set -euo pipefail

dir=${1:?usage: adb-diagnose.sh EMULATOR_DIR}
[[ -f $dir/emulator.pid ]] || exit 0

serial=
[[ -f $dir/emulator.serial ]] && serial=$(cat "$dir/emulator.serial")

{
	echo "---- diagnostics: emulator.log (last 100 lines)"
	tail -n 100 "$dir/emulator.log" 2>&1 | cut -c1-220 || true
	echo "---- diagnostics: adb devices -l"
	timeout -k 5 20 adb devices -l 2>&1 || true
	echo "---- diagnostics: adb logcat -d -t 200"
	timeout -k 5 60 adb ${serial:+-s "$serial"} logcat -d -t 200 2>&1 | cut -c1-220 || true
	echo "---- diagnostics: end"
} >&2
