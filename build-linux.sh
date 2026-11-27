#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p out
CGO_ENABLED=0 go build -o out/pg-cli ./cmd/pg-cli
