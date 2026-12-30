# Local development

You need Node 20 or later, pnpm, Go 1.27, and Docker.

```sh
pnpm install
pnpm dev
```

This starts PostgreSQL, the API, and the three web apps. The API uses test-only
keys and makes no real payments or messages.

| App        | Address               |
| ---------- | --------------------- |
| API        | http://localhost:3000 |
| Admin      | http://localhost:3001 |
| Agent      | http://localhost:3002 |
| Storefront | http://localhost:3003 |

## Sign in

The first start prints an `enrollmentToken` in the API's output. Enter it at
http://localhost:3001/enroll within 15 minutes to create your administrator
passkey. If it expires, get another one. This works only while there is no
member of staff:

```sh
apps/api/scripts/dev.sh --fresh
```

`--fresh` deletes the local database and starts again, so stop `pnpm dev` first.

Agents register at http://localhost:3002. Codes that would go by SMS appear in
the API's output instead.

## Real test payments and messages

Copy `apps/api/.env.example` to `apps/api/.env` and add your Paystack test key.
Hubtel and Loops settings go there too. The web apps read their own `.env`
files; each has an `.env.example`.

`NEXT_PUBLIC_DASHCHECKER_STOREFRONT_URL` is built into the agent app. After you
change it, build the app again, or store links keep the old address.

## The database

It is kept between runs, on `127.0.0.1:5432`, in the database
`dashchecker_dev`. Stop it with `docker compose down`. To delete it, use
`docker compose down --volumes`.

## Checks

```sh
pnpm typecheck
pnpm lint
```

The API's own tests are in [its README](../apps/api/README.md), and the tests
from outside are in [the contract suite](../packages/api-contract/README.md).
