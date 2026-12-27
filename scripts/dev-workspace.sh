#!/usr/bin/env bash
# Write a Go workspace file, OUTSIDE this repository, that builds the provider
# against a local checkout of the Pantech Terraform provider.
#
#   scripts/dev-workspace.sh /path/to/terraform-provider-pantechdynamics ../pulumi-pantech.work
#   export GOWORK=$PWD/../pulumi-pantech.work
#
# If the checkout predates the exported constructor package (provider/), a
# small module that exports it is written next to the workspace file, so the
# Terraform checkout itself is never modified.
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "usage: $0 <terraform-provider-checkout> <workspace-file>" >&2
  exit 2
fi

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
tf_dir="$(cd "$1" && pwd -P)"
work_file="$2"
work_dir="$(mkdir -p "$(dirname "$work_file")" && cd "$(dirname "$work_file")" && pwd -P)"
work_file="$work_dir/$(basename "$work_file")"

case "$work_dir/" in
  "$repo_root"/*)
    echo "error: the workspace file must be outside $repo_root" >&2
    exit 1
    ;;
esac

tf_module="$(cd "$tf_dir" && go list -m)"
if [[ "$tf_module" != "github.com/Pantech-Dynamics/terraform-provider-pantechdynamics" ]]; then
  echo "error: $tf_dir is module $tf_module, not the Pantech Terraform provider" >&2
  exit 1
fi

uses=("$repo_root/provider")

if [[ ! -d "$tf_dir/provider" ]]; then
  shim_dir="$work_dir/pantech-tf-provider-export"
  mkdir -p "$shim_dir"
  go_version="$(sed -n 's/^go //p' "$tf_dir/go.mod")"
  cat > "$shim_dir/go.mod" <<MOD
module github.com/Pantech-Dynamics/terraform-provider-pantechdynamics/provider

go $go_version

require github.com/Pantech-Dynamics/terraform-provider-pantechdynamics v0.0.0
MOD
  cat > "$shim_dir/provider.go" <<'SRC'
// Package provider exposes the Pantech Terraform provider constructor.
package provider

import (
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"

	internal "github.com/Pantech-Dynamics/terraform-provider-pantechdynamics/internal/provider"
)

// New returns a provider factory for the given release version.
func New(version string) func() fwprovider.Provider {
	return internal.New(version)
}
SRC
  uses+=("$shim_dir")
  echo "note: $tf_dir has no provider/ package; wrote an export module in $shim_dir" >&2
fi

go_version="$(sed -n 's/^go //p' "$repo_root/provider/go.mod")"
{
  echo "go $go_version"
  echo
  echo "use ("
  for u in "${uses[@]}"; do echo "	$u"; done
  echo ")"
  echo
  # A replace (rather than a use) also covers the version provider/go.mod
  # requires, which may not be tagged yet.
  echo "replace github.com/Pantech-Dynamics/terraform-provider-pantechdynamics => $tf_dir"
} > "$work_file"

echo "wrote $work_file"
echo "run: export GOWORK=$work_file"
