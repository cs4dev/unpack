#!/usr/bin/env bash
# Prepares the project. Safe to run again: it never changes a setting already in .env.
# It loads the small sample data set when none is loaded or the loaded one is out of date.
# --no-db skips the database container (CI provides its own).
set -euo pipefail
cd "$(dirname "$0")/.."
if [ ! -f .env ]; then
  (umask 077; sed "s/^DB_PASSWORD=.*/DB_PASSWORD=${DB_PASSWORD:-$(openssl rand -hex 24)}/" .env.example > .env)
  echo "Created .env"
fi
for name in READER_PASSWORD LIMITS_SECRET; do
  if ! grep -q "^$name=." .env; then
    kept=$(grep -v "^$name=$" .env)
    printf '%s\n%s=%s\n' "$kept" "$name" "$(openssl rand -hex 24)" > .env
    echo "Added $name to .env"
  fi
done
if ! grep -q "^SITE_PASSWORD_HASH=." .env; then
  echo "SITE_PASSWORD_HASH=off" >> .env
  echo "Added SITE_PASSWORD_HASH to .env: no password on this computer"
fi
pnpm -C web install --frozen-lockfile
(cd server && go mod download)
[ "${1:-}" = "--no-db" ] || docker compose up -d --wait db
(set -a; . ./.env; set +a; go run -C server ./cmd/generate -if-missing)
echo "Ready. Start with: bash scripts/run.sh"
