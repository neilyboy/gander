#!/bin/sh
set -eu
here=$(cd "$(dirname "$0")" && pwd)
tag=${1:?supply the upstream release tag}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git -c advice.detachedHead=false clone --quiet --depth 1 --branch "$tag" -- "${QLAUNCHER_UPSTREAM:-https://github.com/cygnusx-1-org/qlauncher.git}" "$work/src"
git -C "$work/src" rev-parse HEAD
sh "$here/prepare.sh" "$work/src"
echo "Source checks only. No Gradle, signing, publishing or device changes."
