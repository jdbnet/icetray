#!/usr/bin/env bash
set -euo pipefail

# Refresh every committed icon from assets/icon.svg when the logo changes.
cd "$(dirname "$0")/.."

LOGO="assets/icon.svg"
SRC="assets/icon.png"
ANDROID_SRC="assets/icon-android.png"
BG="#0B0C10"
ANDROID_RES="build/android/app/src/main/res"

if [[ ! -f "$LOGO" ]]; then
  echo "missing $LOGO" >&2
  exit 1
fi
if ! command -v rsvg-convert >/dev/null 2>&1; then
  echo "rsvg-convert is required" >&2
  exit 1
fi
if ! command -v magick >/dev/null 2>&1; then
  echo "ImageMagick magick is required" >&2
  exit 1
fi
if ! command -v wails3 >/dev/null 2>&1; then
  echo "wails3 is required to generate .icns and .ico" >&2
  exit 1
fi

mkdir -p build/windows build/darwin \
  "$ANDROID_RES/drawable" \
  "$ANDROID_RES/mipmap-mdpi" \
  "$ANDROID_RES/mipmap-hdpi" \
  "$ANDROID_RES/mipmap-xhdpi" \
  "$ANDROID_RES/mipmap-xxhdpi" \
  "$ANDROID_RES/mipmap-xxxhdpi"

# render SIZE DEST draws the logo as a transparent square.
render() {
  rsvg-convert -w "$1" -h "$1" "$LOGO" -o "$2"
}

render 256 "$SRC"
# 512 is the largest size AppImage tooling accepts.
render 512 build/appicon.png

# Android adaptive icons crop the edges, so the logo sits at half size in the middle.
rsvg-convert -w 216 -h 216 "$LOGO" \
  | magick -size 432x432 xc:none png:- -gravity center -composite PNG32:"$ANDROID_SRC"
cp -f "$ANDROID_SRC" "$ANDROID_RES/drawable/ic_launcher_foreground.png"

wails3 generate icons \
  -input build/appicon.png \
  -macfilename build/darwin/icons.icns \
  -windowsfilename build/windows/icon.ico
cp -f build/windows/icon.ico assets/icon.ico
cp -f build/darwin/icons.icns build/darwin/dmg-file-icon.icns

render 1024 build/darwin/dmg-file-icon.png

# Empty icon slots for the .app and Applications alias; arrow matches the UI accent.
magick -size 540x380 xc:'#0b0c10' \
  -fill '#1a1f2e' -draw 'circle 270,-40 270,220' \
  -fill '#4aa8ff' -stroke none -draw 'polygon 248,168 248,212 312,190' \
  -strip PNG8:build/darwin/dmg-background.png

resize_square() {
  local size="$1"
  local dest="$2"
  magick "$ANDROID_SRC" -background "$BG" -alpha remove -alpha off -filter Lanczos \
    -resize "${size}x${size}" "$dest"
}

resize_round() {
  local size="$1"
  local dest="$2"
  local cx=$((size / 2))
  magick "$ANDROID_SRC" -background "$BG" -alpha remove -alpha off -filter Lanczos \
    -resize "${size}x${size}" \
    \( +clone -alpha extract -fill white -colorize 100 \
      -fill black -draw "circle ${cx},${cx} ${cx},0" -alpha off -negate \) \
    -compose CopyOpacity -composite "$dest"
}

# Web player, installable app and website.
cp -f "$LOGO" frontend/public/icon.svg
render 256 frontend/public/icon.png
render 192 frontend/public/icon-192.png
render 512 frontend/public/icon-512.png
render 256 website/public/icon.png
rsvg-convert -w 320 -h 320 "$LOGO" \
  | magick -size 512x512 xc:'#0e0f11' png:- -gravity center -composite frontend/public/icon-maskable.png

resize_square 48  "$ANDROID_RES/mipmap-mdpi/ic_launcher.png"
resize_round  48  "$ANDROID_RES/mipmap-mdpi/ic_launcher_round.png"
resize_square 72  "$ANDROID_RES/mipmap-hdpi/ic_launcher.png"
resize_round  72  "$ANDROID_RES/mipmap-hdpi/ic_launcher_round.png"
resize_square 96  "$ANDROID_RES/mipmap-xhdpi/ic_launcher.png"
resize_round  96  "$ANDROID_RES/mipmap-xhdpi/ic_launcher_round.png"
resize_square 144 "$ANDROID_RES/mipmap-xxhdpi/ic_launcher.png"
resize_round  144 "$ANDROID_RES/mipmap-xxhdpi/ic_launcher_round.png"
resize_square 192 "$ANDROID_RES/mipmap-xxxhdpi/ic_launcher.png"
resize_round  192 "$ANDROID_RES/mipmap-xxxhdpi/ic_launcher_round.png"
