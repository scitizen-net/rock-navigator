#!/bin/sh
# Tests, then builds RockNavigator.exe for Windows and RockNavigator.bin for Linux into the given folder (./dist).
set -eu
out=${1:-./dist}
mkdir -p "$out"
out=$(cd "$out" && pwd)
cd "$(dirname "$0")"
export CGO_ENABLED=0
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags='-H=windowsgui -s -w' -o "$out/RockNavigator.exe" .
python3 embed_icon.py "$out/RockNavigator.exe" assets/icon.ico
python3 verify_icon.py "$out/RockNavigator.exe" assets/icon.ico
GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$out/RockNavigator.bin" .
