#!/usr/bin/env bash
# Runs this API on port 3000 for the web apps to use, with its own local
# database, test-only keys, and no real payments or messages. Needs Docker and
# Go. Sign-in codes appear in the log. Pass --fresh to start over.
set -euo pipefail
cd "$(dirname "$0")/.."
database=dashchecker_try
compose=(docker compose -f ../api/compose.test.yml -p dashchecker-api-test)
sql() { "${compose[@]}" exec -T postgres psql -qAtU dashchecker_test -d postgres -c "$1"; }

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
export DATABASE_URL="postgresql://dashchecker_test:dashchecker_test@127.0.0.1:55434/$database"
export DASHCHECKER_CRYPTO_KEYS_JSON="{${keys#,}}" PAYSTACK_SECRET_KEY=sk_test_local
export INTERNAL_AUTH_RP_NAME="Dashchecker (local)" INTERNAL_AUTH_RP_ID=localhost
export INTERNAL_AUTH_ORIGIN=http://localhost:3001 APP_ENV=development PORT=3000

go build -trimpath -o dist/dashchecker ./cmd/dashchecker
dist/dashchecker migrate
dist/dashchecker seed
if [ -n "${new:-}" ]; then
  echo "Enter this enrollmentToken at http://localhost:3001/enroll within 15 minutes:"
  dist/dashchecker bootstrap-admin "Local Administrator"
fi
exec dist/dashchecker serve
