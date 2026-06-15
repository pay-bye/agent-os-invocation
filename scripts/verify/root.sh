#!/usr/bin/env bash

verify_unit() {
  local started
  local host_root
  started="$(now)"
  host_root="$(contract_host_root)"

  run_step "$started" "toolchain version verification" 5 verify_toolchain
  run_step "$started" "gofmt clean check" 5 verify_format
  run_step "$started" "architecture tests" 30 env CONTRACT_HOST_ROOT="$host_root" go test -count=1 ./tests/architecture
  run_step "$started" "unit tests" 60 env CONTRACT_HOST_ROOT="$host_root" go test -count=1 ./...
  run_step "$started" "stepdown" 10 verify_stepdown
  run_step "$started" "selected driver gate" 60 verify_selected_drivers

  echo "unit gate total: $(( "$(now)" - started ))s"
}
