#!/bin/sh
set -eu

export GOWORK=off
framework_dir="$(pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT

# Build from the framework because the fixture modules may already be stale.
go build -o "$scratch/" ./cmd/no-js ./cmd/templgen
cp -R e2e/testdata "$scratch/apps"
for app in "$scratch"/apps/*; do
  (
    cd "$app"
    go mod edit "-replace=github.com/RevoTale/no-js/v2=$framework_dir"
    "$scratch/no-js" gen routes -root .
    set -- -base . -path web/generated -path web/view
    if [ -d web/components ]; then
      set -- "$@" -path web/components
    fi
    "$scratch/templgen" "$@"
    go mod tidy
    go mod edit -replace=github.com/RevoTale/no-js/v2=../../..
  )
done

# Only publish module files once every generated app resolves its imports.
for app in "$scratch"/apps/*; do
  cp "$app/go.mod" "$app/go.sum" "e2e/testdata/${app##*/}/"
done
