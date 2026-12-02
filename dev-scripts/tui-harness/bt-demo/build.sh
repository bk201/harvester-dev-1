#!/bin/sh
# Build the demo for amd64 and arm64 in a Go container (no Go needed on the host).
set -e
cd "$(dirname "$0")"
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD":/work:Z -w /work \
  -e HOME=/tmp -e GOFLAGS=-mod=mod docker.io/library/golang:1.26 sh -c '
  for a in amd64 arm64; do CGO_ENABLED=0 GOARCH=$a go build -trimpath -ldflags "-s -w" -o dist/bt-demo-$a .; done'
ls -l dist
