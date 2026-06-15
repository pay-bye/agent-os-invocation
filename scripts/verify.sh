#!/usr/bin/env bash
set -euo pipefail

main() {
  local script_dir
  script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

  # shellcheck source=scripts/verify/lib.sh
  source "$script_dir/verify/lib.sh"
  # shellcheck source=scripts/verify/root.sh
  source "$script_dir/verify/root.sh"
  # shellcheck source=scripts/verify/drivers.sh
  source "$script_dir/verify/drivers.sh"

  cd "$(root)"
  prepare_go_toolchain

  case "${1:-}" in
    --unit)
      verify_unit
      ;;
    --integration)
      echo "integration gate is not specified" >&2
      return 2
      ;;
    "")
      echo "missing mode: expected --unit" >&2
      return 2
      ;;
    *)
      echo "unknown mode: $1" >&2
      return 2
      ;;
  esac
}

main "$@"
