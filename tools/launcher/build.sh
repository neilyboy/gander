#!/bin/sh
# Rebuild the Gander launcher on top of a newer QLauncher release.
#
#   tools/launcher/build.sh <upstream tag> <keystore.properties> [output folder]
#
# The patches add a clock-side option and local clock-size evidence.
# Gander installs the launcher from the releases of
# the fork named in its app catalog ("gander-launcher").
#
# keystore.properties names your own signing key (storeFile, storePassword,
# keyAlias, keyPassword). Keep using the same key: Android only updates an
# app in place when the new build is signed like the installed one. The key
# never belongs in a repository.
#
# Needs git, a JDK 17+ and the Android SDK (ANDROID_HOME).
set -eu
tag=${1:?upstream tag, for example 0.3.0}
props=$(realpath "${2:?path to keystore.properties}")
out=$(realpath -m "${3:-./launcher-build}")
here=$(cd "$(dirname "$0")" && pwd)
upstream=${QLAUNCHER_UPSTREAM:-https://github.com/cygnusx-1-org/qlauncher.git}
build=${GANDER_BUILD:-1}
case "$build" in ''|*[!0-9]*|0*) echo "Expected a positive GANDER_BUILD" >&2; exit 1;; esac
umask 077

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git clone --quiet --depth 1 --branch "$tag" "$upstream" "$work/src"
cd "$work/src"
sh "$here/prepare.sh" "$work/src"
version=$(sed -n 's/^ *versionName = "\(.*\)"/\1/p' app/build.gradle.kts | head -1)
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "Review upstream version" >&2; exit 1; }
sed -i "s/^\( *versionName = \)\"$version\"/\1\"$version-gander.$build\"/" app/build.gradle.kts
test -s "$props" && test ! -e keystore.properties && test ! -L keystore.properties || exit 1
cp "$props" keystore.properties
./gradlew --no-daemon --quiet :app:assembleRelease
mkdir -p "$out"
for apk in app/build/outputs/apk/release/app-*-release.apk; do
  abi=$(basename "$apk" | sed 's/^app-//; s/-release\.apk$//')
  cp "$apk" "$out/QLauncher-$version-gander.$build-$abi.apk"
done
echo "Built $version-gander.$build in $out"
if [ -n "${GANDER_PREVIOUS_APK:-}" ]; then
  sh "$here/verify.sh" "$GANDER_PREVIOUS_APK" "$out/QLauncher-$version-gander.$build-universal.apk"
fi
echo "Review source and signing certificate before publishing the universal APK as a prerelease."
