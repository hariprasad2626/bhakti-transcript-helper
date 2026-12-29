#!/bin/sh
# Cross-compile the helper for Windows, Linux, and macOS (Apple silicon +
# Intel), run the tests first. A ~10 MB static binary, no runtime, no
# installer: the volunteer downloads one file, double-clicks it, picks a
# folder, and the binary keeps itself and yt-dlp updated there.
set -e
cd "$(dirname "$0")"
go test ./...
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/BhaktiTranscriptHelper.exe .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/bhakti-transcript-helper-linux .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/bhakti-transcript-helper-macos-arm64 .
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/bhakti-transcript-helper-macos-amd64 .
ls -la dist/
