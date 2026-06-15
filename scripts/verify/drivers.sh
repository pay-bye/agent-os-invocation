#!/usr/bin/env bash

verify_selected_drivers() {
  local selected_root
  local -a selected_roots
  mapfile -t selected_roots < <(selected_driver_roots)

  for selected_root in "${selected_roots[@]}"; do
    selected_root="$(root)/$selected_root"
    if [[ ! -d "$selected_root" ]]; then
      continue
    fi
    verify_driver_root "$selected_root"
  done
}

verify_driver_root() {
  local selected_root="$1"

  if [[ ! -x "$selected_root/scripts/verify.sh" ]]; then
    echo "selected driver gate missing: $selected_root/scripts/verify.sh" >&2
    return 1
  fi

  (
    cd "$selected_root"
    ./scripts/verify.sh --unit
  )
}

selected_driver_roots() {
  local parser
  parser="$(mktemp --suffix=.go)"
  cat >"$parser" <<'GO'
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type manifest struct {
	SelectedDriverRoots struct {
		Roots []string `json:"roots"`
	} `json:"selected_driver_roots"`
}

func main() {
	file, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer file.Close()

	var item manifest
	if err := json.NewDecoder(file).Decode(&item); err != nil {
		panic(err)
	}
	for _, root := range item.SelectedDriverRoots.Roots {
		fmt.Println(root)
	}
}
GO
  if ! go run "$parser" "$(root)/quality/boundary-manifest.json"; then
    rm -f "$parser"
    return 1
  fi
  rm -f "$parser"
}
