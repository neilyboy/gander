#!/bin/sh
# Compare a universal launcher candidate to a trusted installed APK. No private
# key, device access, network access or signing configuration is required.
set -eu
old=${1:?trusted previous APK}
new=${2:?candidate universal APK}
tools=${BUILD_TOOLS:-$(find "${ANDROID_HOME:?set ANDROID_HOME}/build-tools" -mindepth 1 -maxdepth 1 -type d | sort -V | tail -1)}
verify() {
  raw=$("$tools/apksigner" verify --print-certs "$1") || return 1
  # Android SDK and Debian's verifier use different prefixes.
  digest=$(printf '%s\n' "$raw" | sed -nE 's/^(Signer #[0-9]+|V[0-9.]+ Signer):? certificate SHA-256 digest: ([a-fA-F0-9]{64})$/\2/p')
  [ "${#digest}" = 64 ] || { echo "Expected one verified signer" >&2; return 1; }
  printf '%s' "$digest"
}
manifest() {
  "$tools/aapt" dump badging "$1" | sed -n '1p'
}
version() {
  printf '%s\n' "$1" | sed -n "s/^package: name='org\.cygnusx1\.qlauncher' versionCode='\([0-9]*\)'.*/\1/p"
}
first=$(verify "$old")
second=$(verify "$new")
[ "$first" = "$second" ] || { echo "Signing certificate differs" >&2; exit 1; }
before=$(version "$(manifest "$old")")
info=$(manifest "$new")
after=$(version "$info")
[ -n "$before" ] && [ -n "$after" ] && [ "$after" -gt "$before" ] || { echo "Expected a newer QLauncher package" >&2; exit 1; }
name=$(printf '%s\n' "$info" | sed -nE "s/.*versionName='([0-9]+\.[0-9]+\.[0-9]+-gander\.[0-9]+)'.*/\1/p")
[ -n "$name" ] && [ "$(basename "$new")" = "QLauncher-$name-universal.apk" ] || { echo "Use the matching universal Gander filename" >&2; exit 1; }
for abi in arm64-v8a armeabi-v7a; do
  unzip -Z1 "$new" | grep -q "^lib/$abi/.*\.so$" || { echo "Missing $abi" >&2; exit 1; }
done
echo "Verified QLauncher $name ($before -> $after), both ARM variants and same signer"
sha256sum "$new"
