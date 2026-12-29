#!/usr/bin/env bash
# Proves that the Go migrations build the same schema as the Prisma ones, except
# for the lines in schema-differences.diff. Needs the test database:
#   docker compose -f apps/api/compose.test.yml -p dashchecker-api-test up -d --wait
# Pass --update to rewrite the list, then read what changed.
set -euo pipefail
cd "$(dirname "$0")/.."
expected=scripts/schema-differences.diff
work=$(mktemp -d)

# pg_dump must match the server's version, so use the server's own copy.
in_database() {
  docker compose -f ../api/compose.test.yml -p dashchecker-api-test \
    exec -T postgres "$@"
}
sql() { in_database psql -qU dashchecker_test -d postgres -v ON_ERROR_STOP=1 -c "$1"; }
clean_up() {
  rm -r "$work"
  sql 'DROP DATABASE IF EXISTS schema_prisma' 2>/dev/null
  sql 'DROP DATABASE IF EXISTS schema_go' 2>/dev/null
}
trap clean_up EXIT

dump() {
  in_database pg_dump -U dashchecker_test --schema-only --no-owner \
    --no-privileges -T _prisma_migrations -T schema_migration "$1" |
    grep -vE '^(\\(un)?restrict |--|$)'
}
for name in schema_prisma schema_go; do
  sql "DROP DATABASE IF EXISTS $name" 2>/dev/null
  sql "CREATE DATABASE $name"
done
server=postgresql://dashchecker_test:dashchecker_test@127.0.0.1:55434
DATABASE_URL=$server/schema_prisma DIRECT_URL=$server/schema_prisma \
  pnpm --filter @dashchecker/api db:migrate:deploy >"$work/prisma.log" 2>&1 ||
  { cat "$work/prisma.log"; exit 1; }
DIRECT_URL=$server/schema_go go run ./cmd/dashchecker migrate

dump schema_prisma >"$work/prisma.sql"
dump schema_go >"$work/go.sql"
[[ $(grep -c '^CREATE TABLE' "$work/go.sql") -gt 30 ]] || { echo "The dump is incomplete"; exit 1; }
diff -U0 "$work/prisma.sql" "$work/go.sql" | grep -E '^[-+]' | sed 1,2d >"$work/actual.diff" || true

if [[ ${1:-} == --update ]]; then
  cp "$work/actual.diff" "$expected"
fi
if diff -u "$expected" "$work/actual.diff"; then
  echo "The schemas match, except for the intended differences"
else
  echo "The schemas differ in ways $expected does not list" >&2
  exit 1
fi
