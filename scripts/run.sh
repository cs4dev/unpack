#!/usr/bin/env bash
# Builds the web app and serves everything at http://127.0.0.1:$PORT. Ctrl+C stops it.
set -euo pipefail
cd "$(dirname "$0")/.."
[ -f .env ] || { echo "Run bash scripts/init.sh first"; exit 1; }
set -a; . ./.env; set +a
pnpm -C web build
go build -C server -o bin/unpack ./cmd/unpack
WEB_DIR=web/dist exec server/bin/unpack
