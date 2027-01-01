#!/usr/bin/env bash
# Operator only. Sets the password that opens the site. Everyone has to type the new one:
#   scripts/set-password.sh root@<host> [file with the password]    the live demo, in /opt/unpack
#   scripts/set-password.sh local [file with the password]          this computer; then start the app again
# Only a hash leaves this computer, and only the hash is stored.
set -euo pipefail
usage="Usage: bash scripts/set-password.sh root@<host>|local [file with the password]"
case "$#:${1:-}" in 1:?*|2:?*) ;; *) echo "$usage" >&2; exit 2 ;; esac
where=$1 from=${2:-}
[[ $where != -* ]] || { echo "$usage" >&2; exit 2; }
cd "$(dirname "$0")/.."
hash() { go run -C server ./cmd/unpack hash-password; }
if [ -n "$from" ]; then
  hash=$(hash < "$from")
else
  read -rsp "New site password (at least 10 characters): " password; echo
  read -rsp "Again: " again; echo
  [ "$password" = "$again" ] || { echo "They are not the same. Nothing was changed." >&2; exit 1; }
  hash=$(printf %s "$password" | hash)
fi
[[ $hash =~ ^[0-9a-f]{32}:[0-9a-f]{64}$ ]] || { echo "No hash was made. Nothing was changed." >&2; exit 1; }
case "$where" in
  local) run=(bash -s); dir=$PWD ;;
  *) run=(ssh -i "${SSH_KEY:-$HOME/.ssh/hostinger}" -o IdentitiesOnly=yes "$where" 'bash -s'); dir=/opt/unpack ;;
esac
{
  printf 'hash=%q where=%q dir=%q\n' "$hash" "$where" "$dir"
  cat <<'REMOTE'
set -euo pipefail
umask 077
cd "$dir"
[ -s .env ] || { echo "There is no .env in $dir." >&2; exit 1; }
{ grep -v '^SITE_PASSWORD_HASH=' .env; echo "SITE_PASSWORD_HASH=$hash"; } > .env.new
mv .env.new .env
if [ "$where" = local ] || [ ! -s version ]; then echo "Password set. Start the app again to use it."; exit 0; fi
exec 9> .lock
flock -w 900 9 || { echo "A deploy is still running. Run this again." >&2; exit 1; }
VERSION=$(cat version) docker compose -f compose.yaml -f compose.app.yaml up -d app < /dev/null
port=$(sed -n 's/^PORT=//p' .env)
for _ in $(seq 60); do
  if curl -fs -m 3 "http://127.0.0.1:$port/api/health" > /dev/null; then echo "Password set. The app is healthy."; exit 0; fi
  sleep 0.5
done
echo "The app does not answer on port $port. Check its log." >&2
exit 1
REMOTE
} | "${run[@]}"
