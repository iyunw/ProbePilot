#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p deploy/releases
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -o deploy/releases/probepilot-linux-amd64 .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -buildvcs=false -o deploy/releases/probepilot-linux-arm64 .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=false -o deploy/releases/probepilot-windows-amd64.exe .
echo "Agent packages built in deploy/releases"
