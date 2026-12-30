# API contract suite

Black-box tests for the [API](../../apps/api/README.md). They use only HTTP, SQL,
and fake Paystack, Hubtel, and Loops servers.

They cover every route. Except where a route cannot refuse a request, each is
called with one it accepts and one it refuses.

## Run

From the repository root:

```bash
docker compose -f apps/api/compose.test.yml -p dashchecker-api-test up -d --wait
pnpm --filter @dashchecker/api build
pnpm --filter @workspace/api-contract test
```

A full run takes about 10 seconds. To run some files only, name part of them:

```bash
pnpm --filter @workspace/api-contract test wallet refunds
```

To run some tests only, add `--only="<name pattern>"`.

The suite creates and drops its own databases, all named `contract_*`. Do not
run it twice at once on one server. No provider account or `.env` file is
needed.

| Variable                | Default                                                      |
| ----------------------- | ------------------------------------------------------------ |
| `CONTRACT_DATABASE_URL` | The `compose.test.yml` server. Its user must be a superuser. |
| `CONTRACT_CONCURRENCY`  | `4` test files at once                                       |

## How it decides

- **Recorded results.** `expected/*.json` holds the status, headers, and body of
  each response, and some database rows and provider requests. IDs, times, and
  tokens become placeholders such as `<uuid:1>`; the same value always gets the
  same placeholder.
- **Direct checks** for what a recording cannot show: overselling, double
  spending, rate limits, encryption formats, and secrets in the logs.

## Change an expected result

Record only a change you intend:

```bash
pnpm --filter @workspace/api-contract record wallet
git diff packages/api-contract/expected
```

Read the diff. Recording saves whatever the API answers, although a server error
fails the test unless it is named there.
