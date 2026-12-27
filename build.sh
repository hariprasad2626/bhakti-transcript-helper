#!/bin/sh
# Cross-compile the helper for Windows (the pilot) and Linux, run the
# tests first. A ~10 MB static exe, no runtime, no installer.
set -e
cd "$(dirname "$0")"
go test ./...
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/BhaktiTranscriptHelper.exe .
CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/bhakti-transcript-helper-linux .
ls -la dist/
