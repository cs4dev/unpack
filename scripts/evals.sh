#!/usr/bin/env bash
# Asks the real AI all 60 test questions and saves the results for the test page (about US$0.02).
# Exits with an error when this version may not ship. Needs the full data set and ANTHROPIC_API_KEY.
#   --load         loads the full data set first when it is missing (CI)
#   --if-changed   only when something the evals test has changed since the last run
set -euo pipefail
cd "$(dirname "$0")/.."
[ ! -f .env ] || { set -a; . ./.env; set +a; } # CI sets the environment itself
go run -C server ./cmd/evals "$@"
