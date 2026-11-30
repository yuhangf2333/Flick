#!/usr/bin/env bash
# Build flick-server for Linux and install it on the VPS.
#   server/deploy/deploy.sh admin@203.0.113.7
set -euo pipefail
target=${1:?usage: deploy.sh user@host}
cd "$(dirname "$0")/.."
bin=$(mktemp -d)/flick-server
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$bin" .
scp -q "$bin" "$target:/tmp/flick-server.new"
ssh -t "$target" 'set -e
  sudo install -m 755 -o root -g root /tmp/flick-server.new /usr/local/bin/flick-server
  rm /tmp/flick-server.new
  sudo systemctl enable flick >/dev/null 2>&1
  sudo systemctl restart flick
  sleep 1
  curl -fsS http://127.0.0.1:8080/healthz && sudo systemctl --no-pager --lines=5 status flick'
