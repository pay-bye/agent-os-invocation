#!/usr/bin/env bash

readonly GO_VERSION="go1.26.4"
readonly UNIT_LIMIT_SECONDS=120
readonly STEPDOWN_PACKAGE="stepdown.dev/go/cmd/stepdown@v0.1.1"
readonly EXPECTED_STEPDOWN_PACKAGE="stepdown.dev/go/cmd/stepdown@v0.1.1"

root() {
  local script_dir
  script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  cd "$script_dir/.." && pwd
}

prepare_go_toolchain() {
  local base_go
  local gopath_bin
  local goroot
  local shim_dir

  base_go="$(command -v go || true)"
  if [[ -n "$base_go" ]]; then
    gopath_bin="$("$base_go" env GOPATH)/bin"
    export PATH="$gopath_bin:$PATH"
  fi

  if ! command -v "$GO_VERSION" >/dev/null 2>&1; then
    echo "$GO_VERSION is required. Install with: GOTOOLCHAIN=local go install golang.org/dl/$GO_VERSION@latest && $GO_VERSION download" >&2
    return 1
  fi

  goroot="$("$GO_VERSION" env GOROOT)"
  if [[ ! -x "$goroot/bin/go" || ! -x "$goroot/bin/gofmt" ]]; then
    echo "$GO_VERSION is installed but not downloaded. Run: $GO_VERSION download" >&2
    return 1
  fi

  shim_dir="$(mktemp -d)"
  ln -s "$goroot/bin/go" "$shim_dir/go"
  ln -s "$goroot/bin/gofmt" "$shim_dir/gofmt"
  export PATH="$shim_dir:$PATH"
  export GOTOOLCHAIN=local
  TOOLCHAIN_SHIM_DIR="$shim_dir"
  trap 'rm -rf "${TOOLCHAIN_SHIM_DIR:-}"' EXIT

  verify_toolchain
}

run_step() {
  local aggregate_started="$1"
  local label="$2"
  local limit="$3"
  shift 3

  local started elapsed
  started="$(now)"
  "$@"
  elapsed="$(( "$(now)" - started ))"
  echo "$label: ${elapsed}s"
  if (( elapsed > limit )); then
    echo "step exceeded: $label elapsed=${elapsed}s ceiling=${limit}s" >&2
    return 1
  fi
  verify_unit_budget "$aggregate_started"
}

verify_unit_budget() {
  local started="$1"
  local elapsed
  elapsed="$(( "$(now)" - started ))"
  if (( elapsed >= UNIT_LIMIT_SECONDS )); then
    echo "unit gate exceeded: elapsed=${elapsed}s ceiling=${UNIT_LIMIT_SECONDS}s" >&2
    return 1
  fi
}

now() {
  date +%s
}

verify_toolchain() {
  local version
  version="$(go version)"
  if [[ "$version" != go\ version\ "$GO_VERSION"* ]]; then
    echo "go version mismatch: got '$version' want '$GO_VERSION'" >&2
    return 1
  fi
}

verify_stepdown() {
  verify_stepdown_pin
  go run "$STEPDOWN_PACKAGE" ./...
}

verify_stepdown_pin() {
  if [[ "$STEPDOWN_PACKAGE" != "$EXPECTED_STEPDOWN_PACKAGE" ]]; then
    echo "stepdown version mismatch: got '$STEPDOWN_PACKAGE' want '$EXPECTED_STEPDOWN_PACKAGE'" >&2
    return 1
  fi
}

verify_format() {
  local files
  local changed

  mapfile -d '' files < <(find . -name '*.go' -print0)
  if (( ${#files[@]} == 0 )); then
    return 0
  fi

  changed="$(gofmt -l "${files[@]}")"
  if [[ -n "$changed" ]]; then
    echo "gofmt changed files:" >&2
    echo "$changed" >&2
    return 1
  fi
}

contract_host_root() {
  local parent
  local source_root
  source_root="$(root)"
  parent="$(dirname "$source_root")"

  local -a matches=()
  local candidate
  while IFS= read -r -d '' candidate; do
    if [[ "$candidate" == "$source_root" ]]; then
      continue
    fi
    if [[ -f "$candidate/contracts/invocation/v1.openapi.yaml" ]]; then
      matches+=("$candidate")
    fi
  done < <(find "$parent" -mindepth 1 -maxdepth 1 -type d -print0)

  case "${#matches[@]}" in
    1)
      printf '%s\n' "${matches[0]}"
      ;;
    0)
      echo "contract host root missing" >&2
      return 1
      ;;
    *)
      echo "contract host root ambiguous: ${matches[*]}" >&2
      return 1
      ;;
  esac
}
