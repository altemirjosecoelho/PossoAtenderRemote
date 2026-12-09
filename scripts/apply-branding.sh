#!/usr/bin/env bash
# Põe as imagens geradas por make-icons.sh por cima das do RustDesk, antes de compilar.
# Uso: scripts/apply-branding.sh <pasta das imagens> <pasta do upstream>
set -euo pipefail

icons="$(cd "${1:?informe a pasta das imagens}" && pwd)"
upstream="$(cd "${2:?informe a pasta do upstream}" && pwd)"

# Ícone do executável, do atalho e da bandeja
cp "$icons/icon.ico" "$upstream/flutter/windows/runner/resources/app_icon.ico"
cp "$icons/icon.ico" "$upstream/res/icon.ico"
cp "$icons/tray-icon.ico" "$upstream/res/tray-icon.ico"
# Imagens que a interface carrega (assets/ entra inteira no pacote)
cp "$icons/icon.svg" "$upstream/flutter/assets/icon.svg"
cp "$icons/icon.png" "$upstream/flutter/assets/icon.png"
cp "$icons/icon.ico" "$upstream/flutter/assets/icon.ico"
