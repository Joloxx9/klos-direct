#!/usr/bin/env bash
# Installs Android SDK packages with sdkmanager, and tries up to three times when the download or the unpacking fails.
#
# Usage: scripts/sdk-install.sh PACKAGE...
#   PACKAGE  a package id as sdkmanager takes it, for example emulator or "system-images;android-24;google_apis;x86_64"
# Needs sdkmanager on PATH and ANDROID_HOME set to the SDK folder. A hosted run once stopped with "Error on ZipFile unknown archive"
# after a truncated download of the system image. sdkmanager keeps a failed download and its install state to resume from, so between
# tries this removes them (the cleanup of ankidroid/Anki-Android#22213): its download folders .temp and .downloadIntermediates, and
# each package's .installer folder. The next try then downloads again and cannot resume from the truncated file. After three
# failures it exits 1.
set -euo pipefail

(($# > 0)) || {
	echo "usage: sdk-install.sh PACKAGE..." >&2
	exit 2
}
sdk=${ANDROID_HOME:?ANDROID_HOME must name the Android SDK folder}

for attempt in 1 2 3; do
	if timeout -k 30 1200 sdkmanager --install "$@"; then
		exit 0
	fi
	echo "sdk-install: sdkmanager failed (try $attempt of 3)" >&2
	if ((attempt < 3)); then
		rm -rf "${sdk:?}/.temp" "${sdk:?}/.downloadIntermediates"
		for pkg in "$@"; do
			rm -rf "${sdk:?}/${pkg//;//}/.installer"
		done
		sleep 5
	fi
done
echo "FAIL sdk-install: sdkmanager failed three times for: $*" >&2
exit 1
