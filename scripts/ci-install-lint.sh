#!/bin/sh
set -eu
version=2.16.0
case "$(uname -m)" in
  x86_64) arch=amd64; checksum=9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758 ;;
  aarch64|arm64) arch=arm64; checksum=528fd13315d32c624407cbd1f8e0193cbb469c3911ff5c998fbc5a40091e1066 ;;
  *) echo 'Unsupported CI architecture' >&2; exit 1 ;;
esac
tool_dir="${CI_TOOLS_DIR:-/usr/local/bin}"
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
archive="golangci-lint-${version}-linux-${arch}"
curl -fsSL --retry 3 "https://github.com/golangci/golangci-lint/releases/download/v${version}/${archive}.tar.gz" \
  -o "$scratch/lint.tar.gz"
printf '%s  %s\n' "$checksum" "$scratch/lint.tar.gz" | sha256sum -c -
tar -xzf "$scratch/lint.tar.gz" -C "$scratch" "${archive}/golangci-lint"
mkdir -p "$tool_dir"
install -m 0755 "$scratch/${archive}/golangci-lint" "$tool_dir/golangci-lint"
