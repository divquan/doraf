# API

One Go service: the HTTP API, the background work, and the scheduled jobs.
[ADR-0016](../../docs/decisions/ADR-0016-run-the-api-as-one-small-go-service.md)
says why.

## Work on it

`pnpm dev` at the repository root runs it with the web apps
([local development](../../docs/development.md)). To test it you need Go 1.27
and Docker. From this directory:

```bash
docker compose -f compose.test.yml -p dashchecker-api-test up -d --wait
TEST_DATABASE_URL=postgresql://dashchecker_test:dashchecker_test@127.0.0.1:55434/dashchecker_test go test ./...
```

| Command              | What it does                                                         |
| -------------------- | -------------------------------------------------------------------- |
| `pnpm dev`           | Runs it on port 3000 with a local database                           |
| `pnpm build`         | Builds `dist/dashchecker`                                            |
| `pnpm generate`      | Rebuilds the typed queries after a `queries.sql` or migration change |
| `pnpm check:budgets` | Builds the image and measures size, memory, and speed                |

## Layout

- `cmd/dashchecker`: commands and wiring
- `internal/platform`: what every domain shares
- `internal/<domain>`: one package per module in
  [modules.md](../../docs/architecture/modules.md), each with its `queries.sql`
- `cmd/dashchecker/*_test.go`: whole purchases, withdrawals, and refunds, with
  crowds, repeated webhooks, and crashes at every step. `random_test.go` does
  everything at once in random order; `TEST_SEED` repeats a run and
  `TEST_ROUNDS` makes it longer.
- `migrations`: SQL applied in name order. Add files; never edit an applied one,
  because `migrate` and `serve` refuse a changed file. The previous version is
  still running when a migration is applied, so it must keep working afterwards:
  add first, and remove only what no running version uses.

Transactions take their locks in one order, listed at `InTx` in
`internal/platform/db/tx.go`. Follow it in new code, or two requests can block
each other.

## Background work

`serve` also sends messages, applies scheduled prices, pays withdrawals and
refunds, and checks what is waiting at Paystack. Work is saved in the
`outbox_event` table together with the change that needs it. It is tried up to ten times, then marked `FAILED` with an alert.

To do one round by hand, for example after an outage, run `dashchecker job` with
one of these names:

| Job                         | What it does                                     | `serve` runs it |
| --------------------------- | ------------------------------------------------ | --------------- |
| `outbox-repair`             | Does all saved work that is due                  | all the time    |
| `payment-initialization`    | Opens payments whose first attempt was cut short | every 2 minutes |
| `payment-reconciliation`    | Asks Paystack about payments without an outcome  | every 5 minutes |
| `withdrawal-reconciliation` | Asks Paystack about transfers to agents          | every 5 minutes |
| `refund-reconciliation`     | Asks Paystack about refunds to buyers            | every 5 minutes |
| `invariant-audit`           | Checks that the records add up                   | every day       |

Alerts are log lines with the message `alert`. Set the two alert settings below
to get them by email too. The template in Loops gets `problem` and `reference`.

When an SMS code does not arrive, search the logs for `hubtel`. A code that
Hubtel refused is an error with Hubtel's own message. One that it accepted is
`verification code sent` or `recovery code sent`, with an answer that Hubtel can
use to trace it. Codes, vouchers, and phone numbers are removed first.

## Settings

Any setting can come from a file instead: `NAME_FILE=/path` replaces `NAME`. The
service lists every bad setting at once and never prints a secret.

| Setting                                                                | Needed        | Meaning                                                     |
| ---------------------------------------------------------------------- | ------------- | ----------------------------------------------------------- |
| `APP_ENV`                                                              |               | `development` (default) or `production`                     |
| `PORT`                                                                 |               | Plain HTTP, 3000 by default and 8080 in the image           |
| `DATABASE_URL`                                                         | yes           | Direct or session connection, not a transaction pooler      |
| `DIRECT_URL`                                                           |               | Used for migrations and `seed` instead, for a separate role |
| `DASHCHECKER_CRYPTO_KEYS_JSON`                                         | yes           | Nine keys, all different; see below                         |
| `DASHCHECKER_STOREFRONT_URL`                                           | in production | Where buyers shop                                           |
| `DASHCHECKER_WEB_APP_SECRET`                                           | in production | Shared with the three web apps; see below                   |
| `PAYSTACK_SECRET_KEY`                                                  | yes           | `sk_live_` in production, `sk_test_` otherwise              |
| `PAYSTACK_MODE`, `PAYSTACK_GUEST_EMAIL_DOMAIN`                         | in production | `live`, and a domain you control                            |
| `INTERNAL_AUTH_RP_NAME`, `INTERNAL_AUTH_RP_ID`, `INTERNAL_AUTH_ORIGIN` | yes           | Administrator passkeys                                      |
| `HUBTEL_CLIENT_ID`, `HUBTEL_CLIENT_SECRET`, `HUBTEL_SENDER_ID`         | together      | SMS                                                         |
| `LOOPS_API_KEY`, `LOOPS_VOUCHER_TRANSACTIONAL_ID`                      | together      | Email                                                       |
| `ALERT_EMAIL`, `LOOPS_ALERT_TRANSACTIONAL_ID`                          | together      | Email about problems, through Loops                         |
| `TLS_DOMAINS`                                                          |               | Domains to serve over HTTPS, separated by commas            |

`DASHCHECKER_CRYPTO_KEYS_JSON` is one JSON object with these names, each a value
from `openssl rand -base64 32`: `VOUCHER_MASTER_KEY_BASE64`,
`VOUCHER_FINGERPRINT_KEY_BASE64`, `SESSION_FINGERPRINT_KEY_BASE64`,
`INTERNAL_ENROLLMENT_FINGERPRINT_KEY_BASE64`, `AGENT_PHONE_ENCRYPTION_KEY_BASE64`,
`AGENT_PHONE_FINGERPRINT_KEY_BASE64`, `OTP_FINGERPRINT_KEY_BASE64`,
`ORDER_CONTACT_ENCRYPTION_KEY_BASE64`, and
`ORDER_CONTACT_FINGERPRINT_KEY_BASE64`. If they are lost, nobody can read the
vouchers again. Keep two copies away from the server
([ADR-0012](../../docs/decisions/ADR-0012-use-an-application-held-voucher-master-key.md)).

How long codes and sessions last can be changed too, in seconds:
`AGENT_AUTH_OTP_TTL_SECONDS` (300), `AGENT_AUTH_REGISTRATION_TTL_SECONDS` (900),
`AGENT_AUTH_SESSION_TTL_SECONDS` (2592000),
`INTERNAL_AUTH_CHALLENGE_TTL_SECONDS` (300),
`INTERNAL_AUTH_SESSION_TTL_SECONDS` (28800), and
`INTERNAL_ENROLLMENT_TTL_SECONDS` (900). `AGENT_AUTH_OTP_MAX_ATTEMPTS` is 5.

The web apps call the API for everyone who uses them. Each sends the person's
address with `DASHCHECKER_WEB_APP_SECRET`, so that rate limits count people and
not web apps. Give all four the same value, from `openssl rand -hex 32`. Without
it, everyone on one web app shares one limit.

The web apps take the last address in `X-Forwarded-For`, which must be the one
their own host added. If another proxy or CDN stands in front of that host,
change `callerHeaders` in each app first.

## Run it on a server

`compose.yml` runs the image with a 64 MB limit, a read-only filesystem, no
Linux capabilities, and no root user.

1. Put `compose.yml` and an `api.env` with the settings that are not secret in
   one directory.
2. Put the secrets in `/etc/dashchecker/secrets`: `database-url`,
   `crypto-keys.json`, `web-app-secret`, `paystack-secret-key`,
   `hubtel-client-secret`, and `loops-api-key`. The service runs as user 65532,
   so let that group read them:

   ```bash
   sudo chown -R root:65532 /etc/dashchecker/secrets
   ```

   ```bash
   sudo chmod -R u=rX,g=rX,o= /etc/dashchecker/secrets
   ```

3. Create the schema and products, then start:

   ```bash
   docker compose run --rm api migrate
   ```

   ```bash
   docker compose run --rm api seed
   ```

   ```bash
   docker compose up -d
   ```

4. On a new database, invite the first administrator. It prints a token to enter
   at `/enroll` in the admin app within 15 minutes, and refuses if any member of
   staff exists:

   ```bash
   docker compose run --rm api bootstrap-admin "Full Name"
   ```

`migrate`, `seed`, and `bootstrap-admin` need only `DATABASE_URL`, so they also run
from any computer with Docker, whoever hosts the API:

```bash
docker run --rm -e DATABASE_URL='postgresql://...' <image> bootstrap-admin "Full Name"
```

To update, start the new version. `serve` applies the migrations that are missing
before it takes requests, and logs `migration applied` for each. If one fails, its
changes are undone and the new version does not start. One that needs a table that
stays busy for five seconds fails too, so that sales do not wait for it; start the
new version again.

Run `migrate` from the new image first when a migration takes long, or when
`serve` has a database role that may not change tables. `serve` then finds nothing
to do. It never sets up an empty database, because the address may be wrong.

With `TLS_DOMAINS` set, the service gets and renews its own certificates from
Let's Encrypt, and redirects plain HTTP. Ports 80 and 443 must be reachable. If
something else handles HTTPS, leave it empty and forward to port 8080.

### Back up and restore

A backup is useless without the keys, and the keys must never be stored with it.

```bash
pg_dump -Fc "$DATABASE_URL" > dashchecker.dump
```

To restore, create an empty database, load the backup, point `database-url` at
it, put the keys back, and start the service:

```bash
pg_restore --no-owner --exit-on-error -d "$NEW_DATABASE_URL" dashchecker.dump
```

Then open a paid order and reveal its vouchers. With wrong keys this fails. Last,
check that the records add up:

```bash
docker compose run --rm api job invariant-audit
```
