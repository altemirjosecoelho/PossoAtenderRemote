#!/usr/bin/env bash
# Aplica patches/ sobre uma árvore do RustDesk já baixada (com submódulos).
# Uso: scripts/apply-patches.sh <pasta do upstream>
# Falha se qualquer patch não aplicar: é o sinal de que o upstream mudou.
set -euo pipefail

here="$(cd "$(dirname "$0")/.." && pwd)"
upstream="$(cd "${1:?informe a pasta do upstream}" && pwd)"

apply_dir() {
  local dir="$1" target="$2"
  [ -d "$dir" ] || return 0
  for patch in "$dir"/*.patch; do
    [ -e "$patch" ] || continue
    echo "==> $(basename "$dir")/$(basename "$patch")"
    git -C "$target" apply --verbose "$patch"
  done
}

apply_dir "$here/patches/hbb_common" "$upstream/libs/hbb_common"
apply_dir "$here/patches/rustdesk" "$upstream"
