# API in Go

The replacement for `apps/api`, built in phases by
[Plan 005](../../plans/005-rewrite-api-in-go.md). So far it has configuration,
the database schema, health checks, HTTPS, and the product catalog. The NestJS
API is still the working one.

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

## Layout

- `cmd/dashchecker`: commands and wiring
- `internal/platform`: what every domain shares
- `internal/<domain>`: one package per module in
  [modules.md](../../docs/architecture/modules.md), each with its `queries.sql`
- `migrations`: SQL applied in name order. Add files; never edit an applied one,
  because `migrate` and `serve` refuse a changed file.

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
| `PAYSTACK_SECRET_KEY`                                                  | yes           | `sk_live_` in production, `sk_test_` otherwise            |
| `PAYSTACK_MODE`, `PAYSTACK_GUEST_EMAIL_DOMAIN`                         | in production | `live`, and a domain you control                          |
| `INTERNAL_AUTH_RP_NAME`, `INTERNAL_AUTH_RP_ID`, `INTERNAL_AUTH_ORIGIN` | yes           | Administrator passkeys                                    |
| `HUBTEL_CLIENT_ID`, `HUBTEL_CLIENT_SECRET`, `HUBTEL_SENDER_ID`         | together      | SMS                                                       |
| `LOOPS_API_KEY`, `LOOPS_VOUCHER_TRANSACTIONAL_ID`                      | together      | Email                                                     |
| `TLS_DOMAINS`                                                          |               | Domains to serve over HTTPS, separated by commas          |

Session, code, and token lifetimes keep the names and defaults in
`apps/api/.env.example`.

## Run it on a server

`compose.yml` runs the image with a 64 MB limit, a read-only filesystem, no
Linux capabilities, and no root user.

1. Put `compose.yml` and an `api.env` with the settings that are not secret in
   one directory.
2. Put the secrets in `/etc/dashchecker/secrets`: `database-url`,
   `crypto-keys.json`, `paystack-secret-key`, `hubtel-client-secret`, and
   `loops-api-key`. The service runs as user 65532, so let that group read them:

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

Run `migrate` before starting each new version. `serve` refuses to start on an
older schema.

With `TLS_DOMAINS` set, the service gets and renews its own certificates from
Let's Encrypt, and redirects plain HTTP. Ports 80 and 443 must be reachable. If
something else handles HTTPS, leave it empty and forward to port 8080.
