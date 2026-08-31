#!/usr/bin/env bash
set -euo pipefail

name="${1:-covutil}"
status=0

greet() {
  local target="$1"
  if [[ -z "$target" ]]; then
    status=1
    target="world"
  fi
  printf 'hello %s\n' "$target"
}

greet "$name"
exit "$status"
