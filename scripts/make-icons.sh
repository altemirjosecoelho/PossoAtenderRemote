#!/usr/bin/env bash
# Gera, a partir de branding/icon.svg, as imagens que substituem as do RustDesk.
# Precisa de rsvg-convert (librsvg2-bin) e convert (imagemagick).
# Uso: scripts/make-icons.sh <pasta de saída>
set -euo pipefail

here="$(cd "$(dirname "$0")/.." && pwd)"
out="${1:?informe a pasta de saída}"
mkdir -p "$out"

for size in 16 24 32 48 64 128 256; do
  rsvg-convert -w "$size" -h "$size" "$here/branding/icon.svg" -o "$out/icon-$size.png"
done
convert "$out"/icon-{16,24,32,48,64,128,256}.png "$out/icon.ico"
# A bandeja do RustDesk usa um .ico de imagem única, 32x32
convert "$out/icon-32.png" "$out/tray-icon.ico"
cp "$out/icon-256.png" "$out/icon.png"
cp "$here/branding/icon.svg" "$out/icon.svg"
ls -la "$out"
