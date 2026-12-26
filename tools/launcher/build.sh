#!/bin/sh
# Rebuild the Gander launcher on top of a newer QLauncher release.
#
#   tools/launcher/build.sh <upstream tag> <keystore.properties> [output folder]
#
# The launcher is QLauncher plus one small patch (clock-left.patch: a setting
# that moves the clock to the left). Gander installs it from the releases of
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

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git clone --quiet --depth 1 --branch "$tag" "$upstream" "$work/src"
cd "$work/src"
if ! git apply --3way "$here/clock-left.patch"; then
  echo "The clock patch no longer applies to $tag. Open StatusBar.kt, redo the small change by hand," >&2
  echo "then refresh tools/launcher/clock-left.patch with: git diff > clock-left.patch" >&2
  exit 1
fi
version=$(sed -n 's/^ *versionName = "\(.*\)"/\1/p' app/build.gradle.kts | head -1)
[ -n "$version" ] || { echo "could not read the upstream version" >&2; exit 1; }
sed -i "s/^\( *versionName = \)\"$version\"/\1\"$version-gander.$build\"/" app/build.gradle.kts
cp "$props" keystore.properties
./gradlew --no-daemon --quiet :app:assembleRelease
mkdir -p "$out"
for apk in app/build/outputs/apk/release/app-*-release.apk; do
  abi=$(basename "$apk" | sed 's/^app-//; s/-release\.apk$//')
  cp "$apk" "$out/QLauncher-$version-gander.$build-$abi.apk"
done
echo "Built $version-gander.$build in $out"
echo "Publish with: gh release create v$version-gander.$build -R <your fork> $out/*.apk"
