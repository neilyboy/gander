#!/bin/sh
# Apply and validate the patch in a fresh, disposable upstream checkout.
# Do not run upstream code, load signing settings or touch a TV here.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
cd "${1:?fresh checkout required}"
src=app/src/main/java/org/cygnusx1/qlauncher
require() {
  grep -Fq -- "$2" "$1" || { echo "Review $1: missing $2" >&2; exit 1; }
}
require app/build.gradle.kts 'applicationId = "org.cygnusx1.qlauncher"'
git apply --check "$here/clock-left.patch"
git apply "$here/clock-left.patch"
git apply --check "$here/clock-size.patch"
git apply "$here/clock-size.patch"
require "$src/ui/home/StatusBar.kt" '.testTag("status_bar_gander_" + settings[Keys.Clock.size])'
require "$src/ui/home/StatusBar.kt" 'settings[Keys.Clock.left]'
require "$src/ui/home/StatusBar.kt" 'if (clockLeft) TextAlign.Start'
require "$src/ui/home/StatusBar.kt" 'if (clockLeft) placeables.last().place'
require "$src/ui/home/StatusBar.kt" '.testTag("clock")'
require "$src/ui/home/HomeCard.kt" '.testTag("card_" + item.key)'
require "$src/MainActivity.kt" 'testTagsAsResourceId = true'
require "$src/ui/settings/pages/SettingsPages.kt" 'toggle(Keys.Clock.left,'
require "$src/settings/Keys.kt" 'BoolKey("clock.left", false, theme = true'
require "$src/settings/Keys.kt" 'IntKey("clock.size", 32, 16, 64, 8,'
for key in clock.show clock.format_line2 cards.show_title cards.tv_ratio cards.size cards.spacing cards.loop_limit categories.start_margin categories.top_margin categories.tint_custom_icons idle.keep_clock wallpaper.provider general.check_updates; do
  require "$src/settings/Keys.kt" "\"$key\""
done
code=$(sed -n 's/^ *versionCode = \([0-9]*\) *$/\1/p' app/build.gradle.kts)
case "$code" in ''|*[!0-9]*) echo "Cannot verify upstream version code" >&2; exit 1;; esac
if [ -n "${GANDER_VERSION_CODE:-}" ]; then
  case "$GANDER_VERSION_CODE" in *[!0-9]*|0*) echo "Invalid version code" >&2; exit 1;; esac
  [ "$GANDER_VERSION_CODE" -ge "$code" ] && [ "$GANDER_VERSION_CODE" -le 2100000000 ] || exit 1
  sed -i "s/^\( *versionCode = \)$code *$/\1$GANDER_VERSION_CODE/" app/build.gradle.kts
  code=$GANDER_VERSION_CODE
fi
if [ -n "${GANDER_INSTALLED_CODE:-}" ]; then
  [ "$code" -gt "$GANDER_INSTALLED_CODE" ] || { echo "Build $code is not newer than the installed launcher. Review GANDER_VERSION_CODE." >&2; exit 1; }
fi
echo "Clock patch, UI tags and Slate keys checked. Android build code: $code"
