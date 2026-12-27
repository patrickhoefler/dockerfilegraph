#!/usr/bin/env bash
# Writes the license texts of everything that is compiled into the released
# binaries, except for dockerfilegraph itself, to THIRD_PARTY_LICENSES.txt.
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

output=THIRD_PARTY_LICENSES.txt

# Dependencies differ between platforms, so collect them for all platforms
# that GoReleaser builds.
list_modules() {
  local goos goarch
  for goos in darwin linux windows; do
    for goarch in amd64 arm64; do
      CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go list -deps \
        -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{"\t"}}{{.Dir}}{{end}}{{end}}' \
        . || return 1
    done
  done
}

# Prints a heading, followed by all license files in the given directory.
print_licenses() {
  local name="$1" dir="$2" file found=false

  printf '\n%s\n%s\n%s\n' "$separator" "$name" "$separator"

  for file in "$dir"/{LICENSE,LICENCE,COPYING,NOTICE,PATENTS}*; do
    [[ -f "$file" ]] || continue
    # Patent grants and notices only supplement a license.
    case "${file##*/}" in
      LICENSE* | LICENCE* | COPYING*) found=true ;;
    esac
    printf '\n'
    cat -- "$file"
  done

  if [[ "$found" == false ]]; then
    echo "No license file found for $name in $dir" >&2
    return 1
  fi
}

separator="$(printf '=%.0s' {1..80})"
goroot="$(go env GOROOT)"
goversion="$(go env GOVERSION)"
modules="$(list_modules | LC_ALL=C sort -u)"

{
  echo "dockerfilegraph includes the following third-party software."
  print_licenses "Go standard library $goversion" "$goroot"
  while IFS=$'\t' read -r name dir; do
    print_licenses "$name" "$dir"
  done <<<"$modules"
} >"$output"
