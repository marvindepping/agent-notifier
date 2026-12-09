#!/bin/sh
# Regenerates the committed icon files from the SVG sources in assets/.
# Needs rsvg-convert and ImageMagick (brew install librsvg imagemagick) plus macOS iconutil.
set -eu
cd "$(dirname "$0")/../assets"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# macOS: an .icns from the Apple-grid artwork.
set_dir="$work/AppIcon.iconset"
mkdir "$set_dir"
for size in 16 32 128 256 512; do
  rsvg-convert -w "$size" -h "$size" icon-macos.svg -o "$set_dir/icon_${size}x${size}.png"
  rsvg-convert -w $((size * 2)) -h $((size * 2)) icon-macos.svg -o "$set_dir/icon_${size}x${size}@2x.png"
done
iconutil -c icns -o icon.icns "$set_dir"

# Linux and README: PNGs of the full-bleed artwork.
rsvg-convert -w 256 -h 256 icon.svg -o icon-256.png
rsvg-convert -w 512 -h 512 icon.svg -o icon-512.png

# Windows: a multi-size .ico.
for size in 16 24 32 48 64 128 256; do
  rsvg-convert -w "$size" -h "$size" icon.svg -o "$work/ico-$size.png"
done
magick "$work"/ico-16.png "$work"/ico-24.png "$work"/ico-32.png "$work"/ico-48.png \
  "$work"/ico-64.png "$work"/ico-128.png "$work"/ico-256.png icon.ico

echo "icons written to $(pwd)"
