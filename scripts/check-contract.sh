#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

snapshot() {
  {
    find api/openapi frontend/src/api backend/internal/store -type f \
      -not -path 'backend/internal/store/queries/*' -print 2>/dev/null || true
    printf '%s\n' backend/internal/api/api.gen.go
  } | LC_ALL=C sort | while IFS= read -r file; do
    if [[ -f "$file" ]]; then
      sha256sum "$file"
    else
      printf 'MISSING  %s\n' "$file"
    fi
  done
}

before="$(snapshot)"
mise run generate
after="$(snapshot)"

if [[ "$before" != "$after" ]]; then
  echo "Сгенерированные артефакты отличаются от результата генерации." >&2
  echo "Выполните mise run generate и закоммитьте изменения." >&2
  diff -u <(printf '%s\n' "$before") <(printf '%s\n' "$after") >&2 || true
  exit 1
fi

echo "Сгенерированные артефакты актуальны."
