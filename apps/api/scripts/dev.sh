#!/usr/bin/env bash
# Runs the API on port 3000 for the web apps to use, with a local database that
# is kept, test-only keys, and no real payments or messages. Needs Docker and
# Go. Sign-in codes appear in the log. Settings in apps/api/.env replace the
# ones here. Pass --fresh to start with an empty database.
set -euo pipefail
cd "$(dirname "$0")/.."
database=dashchecker_dev
compose=(docker compose -f ../../compose.yml)
sql() { "${compose[@]}" exec -T postgres psql -qAtU dashchecker -d postgres -c "$1"; }

"${compose[@]}" up -d --wait
if [ "${1:-}" = --fresh ]; then sql "DROP DATABASE IF EXISTS $database WITH (FORCE)"; fi
if [ -z "$(sql "SELECT 1 FROM pg_database WHERE datname = '$database'")" ]; then
  sql "CREATE DATABASE $database"
  new=yes
fi

keys= number=0
for name in VOUCHER_MASTER VOUCHER_FINGERPRINT SESSION_FINGERPRINT \
  INTERNAL_ENROLLMENT_FINGERPRINT AGENT_PHONE_ENCRYPTION AGENT_PHONE_FINGERPRINT \
  OTP_FINGERPRINT ORDER_CONTACT_ENCRYPTION ORDER_CONTACT_FINGERPRINT; do
  number=$((number + 1))
  keys="$keys,\"${name}_KEY_BASE64\":\"$(printf '%032d' $number | base64)\""
done
set -a
DATABASE_URL="postgresql://dashchecker:dashchecker@127.0.0.1:5432/$database"
DASHCHECKER_CRYPTO_KEYS_JSON="{${keys#,}}" PAYSTACK_SECRET_KEY=sk_test_local
INTERNAL_AUTH_RP_NAME="Dashchecker (local)" INTERNAL_AUTH_RP_ID=localhost
INTERNAL_AUTH_ORIGIN=http://localhost:3001 APP_ENV=development PORT=3000
DASHCHECKER_STOREFRONT_URL=http://localhost:3003
if [ -f .env ]; then . ./.env; fi
set +a

go build -trimpath -o dist/dashchecker ./cmd/dashchecker
dist/dashchecker migrate
dist/dashchecker seed
if [ -n "${new:-}" ]; then
  echo "Enter this enrollmentToken at http://localhost:3001/enroll within 15 minutes:"
  dist/dashchecker bootstrap-admin "Local Administrator"
fi
exec dist/dashchecker serve
