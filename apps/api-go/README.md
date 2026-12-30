# API in Go

The replacement for `apps/api`, built in phases by
[Plan 005](../../plans/005-rewrite-api-in-go.md). It now does everything the
NestJS API does, but the NestJS API stays the working one until Phase 7.

## Work on it

Needs Go 1.27. From this directory:

```bash
docker compose -f ../api/compose.test.yml -p dashchecker-api-test up -d --wait
TEST_DATABASE_URL=postgresql://dashchecker_test:dashchecker_test@127.0.0.1:55434/dashchecker_test go test ./...
```

| Command              | What it does                                                         |
| -------------------- | -------------------------------------------------------------------- |
| `pnpm build`         | Builds `dist/dashchecker`                                            |
| `pnpm generate`      | Rebuilds the typed queries after a `queries.sql` or migration change |
| `pnpm check:schema`  | Compares the schema with the Prisma one                              |
| `pnpm check:budgets` | Builds the image and measures size, memory, and speed                |

There is no `dev` script until cutover, because `pnpm dev` would start both APIs
on one port.

To use the web apps with this API, start it from the repository root. It has its
own local database and prints a token for the first administrator:

```bash
apps/api-go/scripts/try.sh
```

In a second terminal, start the admin and agent apps, then open
<http://localhost:3001/enroll>:

```bash
pnpm --filter admin --filter agent --parallel dev
```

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
  because `migrate` and `serve` refuse a changed file.

Transactions take their locks in one order, listed at `InTx` in
`internal/platform/db/tx.go`. Follow it in new code, or two requests can block
each other.

## Background work

`serve` also sends messages, applies scheduled prices, pays withdrawals and
refunds, and checks what is waiting at Paystack. Work is saved in the `outbox_event` table together with the change that
needs it. It is tried up to ten times, then marked `FAILED` with an alert.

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

## Settings

Any setting can come from a file instead: `NAME_FILE=/path` replaces `NAME`. The
service lists every bad setting at once and never prints a secret.

| Setting                                                                | Needed        | Meaning                                                   |
| ---------------------------------------------------------------------- | ------------- | --------------------------------------------------------- |
| `APP_ENV`                                                              |               | `development` (default) or `production`                   |
| `PORT`                                                                 |               | Plain HTTP, 3000 by default and 8080 in the image         |
| `DATABASE_URL`                                                         | yes           | Direct or session connection, not a transaction pooler    |
| `DIRECT_URL`                                                           |               | Used by `migrate` and `seed` instead, for a separate role |
| `DASHCHECKER_CRYPTO_KEYS_JSON`                                         | yes           | The same nine keys as `apps/api`, all different           |
| `DASHCHECKER_STOREFRONT_URL`                                           | in production | Where buyers shop                                         |
| `DASHCHECKER_WEB_APP_SECRET`                                           | in production | Shared with the three web apps; see below                 |
| `PAYSTACK_SECRET_KEY`                                                  | yes           | `sk_live_` in production, `sk_test_` otherwise            |
| `PAYSTACK_MODE`, `PAYSTACK_GUEST_EMAIL_DOMAIN`                         | in production | `live`, and a domain you control                          |
| `INTERNAL_AUTH_RP_NAME`, `INTERNAL_AUTH_RP_ID`, `INTERNAL_AUTH_ORIGIN` | yes           | Administrator passkeys                                    |
| `HUBTEL_CLIENT_ID`, `HUBTEL_CLIENT_SECRET`, `HUBTEL_SENDER_ID`         | together      | SMS                                                       |
| `LOOPS_API_KEY`, `LOOPS_VOUCHER_TRANSACTIONAL_ID`                      | together      | Email                                                     |
| `ALERT_EMAIL`, `LOOPS_ALERT_TRANSACTIONAL_ID`                          | together      | Email about problems, through Loops                       |
| `TLS_DOMAINS`                                                          |               | Domains to serve over HTTPS, separated by commas          |

Session, code, and token lifetimes keep the names and defaults in
`apps/api/.env.example`.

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
   `hubtel-client-secret`, and `loops-api-key`. The service runs as user 65532, so let that group read them:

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

Run `migrate` before starting each new version. `serve` refuses to start on an
older schema.

With `TLS_DOMAINS` set, the service gets and renews its own certificates from
Let's Encrypt, and redirects plain HTTP. Ports 80 and 443 must be reachable. If
something else handles HTTPS, leave it empty and forward to port 8080.
