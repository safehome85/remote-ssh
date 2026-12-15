#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

if [[ ! -f .env ]]; then
  TOKEN=$(openssl rand -hex 24)
  PUBKEY=$(cat ~/.ssh/id_ed25519.pub)
  cat > .env <<EOF
HUB_LISTEN_ADDR=127.0.0.1:8098
HUB_ENROLL_TOKEN=${TOKEN}
AGENT_HUB_URL=wss://support.example.com/ws
AGENT_AUTHORIZED_KEY="${PUBKEY}"
EOF
  chmod 600 .env
fi

set -a
source .env
set +a

mkdir -p dist

echo "Building Oracle hub (linux/arm64)..."
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "-s -w" -o dist/support-hub ./cmd/hub

echo "Building Windows agent (windows/amd64)..."
if command -v go-winres >/dev/null 2>&1 || [ -x "$(go env GOPATH)/bin/go-winres" ]; then
  WINRES_BIN=$(command -v go-winres || echo "$(go env GOPATH)/bin/go-winres")
  "$WINRES_BIN" make --arch amd64 --in cmd/agent/winres/winres.json --out cmd/agent/rsrc
fi
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build \
  -ldflags "-H=windowsgui -X 'main.HubURL=${AGENT_HUB_URL}' -X 'main.EnrollToken=${HUB_ENROLL_TOKEN}' -X 'main.AuthorizedKey=${AGENT_AUTHORIZED_KEY}'" \
  -o dist/support-agent.exe ./cmd/agent

rm -f dist/test-agent.exe
ls -lh dist/
