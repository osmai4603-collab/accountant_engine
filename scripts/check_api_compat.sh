#!/usr/bin/env bash
# Detects unannounced breaking changes in the exported Go API.
#
# The committed baseline lives in docs/api/v1.snapshot. Adding API is allowed
# (MINOR). Removing or changing an existing line is a MAJOR change and fails
# unless the baseline is updated deliberately:
#
#   ./scripts/check_api_compat.sh --update
#
# Package list is adapted for accountant_engine (P7-02): the root module has no
# buildable Go source (tools.go is build-tagged), so the public entry points
# pkg/api and pkg/api/v1 are snapshotted instead. There is no pkg/spi/legacy.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
baseline="$repo_root/docs/api/v1.snapshot"
current="$(mktemp)"
normalized_baseline="$(mktemp)"
normalized_current="$(mktemp)"
trap 'rm -f "$current" "$normalized_baseline" "$normalized_current"' EXIT
module_path="$(awk '/^module /{print $2; exit}' "$repo_root/go.mod")"

packages=(
  "$module_path/pkg/api"
  "$module_path/pkg/api/v1"
  "$module_path/pkg/api/v1/events"
  "$module_path/pkg/api/v1/governance"
  "$module_path/pkg/api/v1/journal"
  "$module_path/pkg/api/v1/ledger"
  "$module_path/pkg/api/v1/reporting"
  "$module_path/pkg/api/v1/subledger"
  "$module_path/pkg/api/v1/types"
  "$module_path/pkg/sdk"
  "$module_path/pkg/sdk/templates"
  "$module_path/pkg/spi/application"
  "$module_path/pkg/spi/events"
  "$module_path/pkg/spi/masterdata"
  "$module_path/pkg/spi/standards"
  "$module_path/pkg/spi/storage"
  "$module_path/pkg/spi/subledger"
  "$module_path/pkg/storage/postgres"
  "$module_path/storage/memory"
  "$module_path/storage/postgres"
)

cd "$repo_root"
go run ./scripts/apisnapshot "${packages[@]}" >"$current"

if [[ "${1:-}" == "--update" ]]; then
  mkdir -p "$(dirname "$baseline")"
  cp "$current" "$baseline"
  echo "api compatibility baseline updated: $baseline"
  exit 0
fi

if [[ ! -f "$baseline" ]]; then
  echo "ERROR: missing API baseline $baseline; run ./scripts/check_api_compat.sh --update" >&2
  exit 1
fi

# The committed snapshot predates the module rename and records
# github.com/osmai4603-collab/accounting_engine. Normalize that historical
# import prefix for comparison without changing the snapshot on disk. The
# snapshot also includes private fields in memory.Driver's rendered struct
# type; its exported methods are still checked, while private layout is ignored.
normalize_snapshot() {
  sed "s#github.com/osmai4603-collab/accounting_engine#$module_path#g" "$1" |
    awk 'index($0, "/storage/memory Driver type ") && index($0, " struct{mu sync.RWMutex;") { next } { print }'
}
normalize_snapshot "$baseline" >"$normalized_baseline"
normalize_snapshot "$current" >"$normalized_current"
removed="$(comm -23 <(sort "$normalized_baseline") <(sort "$normalized_current"))"
if [[ -n "$removed" ]]; then
  echo "ERROR: unannounced breaking API changes detected:" >&2
  echo "$removed" >&2
  echo "If this is an intentional MAJOR change, update the baseline deliberately." >&2
  exit 1
fi

echo "API compatibility check: passed (no removals or signature changes)"
