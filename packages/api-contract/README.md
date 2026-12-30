# API contract suite

Black-box tests for the Dashchecker API. They use only HTTP, SQL, and fake
Paystack, Hubtel, and Loops servers, so the same tests can judge the current
NestJS API and the planned Go one
([Plan 005](../../plans/005-rewrite-api-in-go.md)).

They cover all 77 routes. Except where a route cannot refuse a request, each is
called with one it accepts and one it refuses.

## Run

From the repository root:

```bash
docker compose -f apps/api/compose.test.yml -p dashchecker-api-test up -d --wait
pnpm --filter @dashchecker/api build
pnpm --filter @dashchecker/api-go build
pnpm --filter @workspace/api-contract test
```

A full run takes about 30 seconds. To run some files only, name part of them:

```bash
pnpm --filter @workspace/api-contract test wallet refunds
```

To run some tests only, add `--only="<name pattern>"`.

The suite creates and drops its own databases, all named `contract_*`. Do not
run it twice at once on one server. No provider account or `.env` file is
needed, and calls to any other outside address are blocked.

| Variable                | Default                                                          |
| ----------------------- | ---------------------------------------------------------------- |
| `CONTRACT_DATABASE_URL` | The `compose.test.yml` server. Its user must be a superuser.     |
| `CONTRACT_TARGET`       | `nest`; or `go`, after `pnpm --filter @dashchecker/api-go build` |
| `CONTRACT_CONCURRENCY`  | `4` test files at once                                           |

## How it decides

- **Recorded results.** `expected/*.json` holds the current API's status,
  `cache-control`, `content-type`, and body for each request, and some database
  rows and provider requests. IDs, times, and tokens become placeholders such as
  `<uuid:1>`; the same value always gets the same placeholder.
- **Direct checks** for what a recording cannot show: overselling, double
  spending, rate limits, encryption formats, and secrets in the logs.
- **Both at once.** `interop.test.ts` runs the two APIs on one database made by
  NestJS, so it needs both built. Each must read what the other wrote, and finish
  orders that the other started.
- **Known problems.** `testKnownProblem` marks a problem numbered in Plan 005.
  On a target that lists the number in `knownProblems`, the test must fail. Once
  the problem is fixed the run fails until the number is removed.

## Change an expected result

Only record from the NestJS API, and only for a change you intend:

```bash
pnpm --filter @workspace/api-contract record wallet
git diff packages/api-contract/expected
```

Read the diff. Recording saves whatever the API answers, although a server error
fails the test unless it is named there.

## The Go API

`src/targets/go.ts` runs the Go API, and has no known problems to excuse. CI
runs the whole suite against it. Only `interop.test.ts`, which needs both APIs,
and `outbox-task.test.ts` are left out, because they start from the NestJS one.
`manual-payouts.test.ts` runs only against Go, which is where that feature is.

`outboxTask` is `null` there because the outbox runs inside the API. Remove
that route from `src/routes.ts` once the NestJS API is gone.
