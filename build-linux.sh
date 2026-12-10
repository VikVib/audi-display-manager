#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
release="$root/release"
mkdir -p "$release"
cd "$root/relay"

GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
    -ldflags '-s -w -X main.desktopBuild=1' \
    -o "$release/audi-display-manager" .