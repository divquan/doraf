# Plan 005: Rewrite the API as one small Go service

## Status

- **State**: Built and in place (2026-12-30). The live sandbox run
  remains; it needs a server and provider accounts.
- **Planned at**: commit `bb65502`, 2026-12-29
- **Risk**: HIGH. This ports all money, voucher, and wallet logic.
- **Replaces**: Plans 002–004 as the deployment target. The Cloud Tasks and
  Cloud Run work is removed at cutover.

### Decided by the product owner (2026-12-29)

| Decision | Choice |
| --- | --- |
| Runtime | Go |
| Hosting | One small always-on server |
| Processes | One container runs the API, outbox, and scheduled work |
| Existing data | Nothing is live, so cut over in one step |

These change parts of ADR-0004, 0005, 0006, 0010, and 0012.
[ADR-0016](../docs/decisions/ADR-0016-run-the-api-as-one-small-go-service.md)
records that and is accepted.

## Goal and budgets

One container from one small image, with nothing else to run except
PostgreSQL.

"Today" is the current API, measured. "Go spike" is a throwaway binary with a
database pool and the passkey library, serving one real endpoint
(`GET /v1/catalog/products`) from the same database. Both ran on the same
4-core machine with local PostgreSQL 16; load was 10,000 requests at
concurrency 20. The spike is a floor, not a forecast, so the budgets leave
room above it.

| | Today | Go spike | Budget |
| --- | ---: | ---: | ---: |
| Image, unpacked | 1.71 GB | 18 MB | 30 MB |
| Image, compressed | 323 MB | 5 MB | 12 MB |
| Memory, idle | 157 MB | 9 MB | 20 MB |
| Memory, after load | 388 MB | 18 MB | 48 MB |
| Start to first healthy response | ~800 ms | ~10 ms | 100 ms |
| CPU per 1,000 requests | 0.53 s | 0.08 s | 0.15 s |

Run the container with a **64 MB hard limit**. The spike also survived a 24 MB
limit at a quarter of a CPU with no failed requests.

Most of today's image is a 1.23 GB `node_modules` holding every workspace's
dependencies, including the web apps' and development tools. At runtime the
largest single dependency is the Cloud Tasks client, which this plan removes.

## Problems found

The rewrite must fix these, not port them. All were observed running. Except for
problem 6, each has an expected-failure test in
[`packages/api-contract`](../packages/api-contract/README.md).

1. **Simultaneous checkouts fail.** With 60 vouchers in stock:

   | Checkouts at once | Failed today | Failed with read-committed |
   | ---: | ---: | ---: |
   | 2 | 20% | 0% |
   | 5 | 40% | 0% |
   | 10 | 70% | 0% |
   | 20 | 73% | 0% |

   `createWebOrder` uses serializable isolation with three immediate retries,
   and the retry misses two of the error forms Prisma raises
   (`apps/api/src/orders/orders.service.ts:811`). Buyers would see a 500. The
   existing row locks already prevent double allocation: read-committed gave
   185 successes out of 185 and no voucher reserved twice.
2. **All buyers share one rate limit.** The limiter keys on IP,
   but every call arrives from a web app's server and none of them forwards the
   buyer's address. Requests for different agents started getting `429` after
   ten in a minute.
3. **Agent OTP routes have no rate limit.** Anyone can trigger paid SMS
   messages in bulk (finding F-10 in the serverless report).
4. **Post-commit publishing can be skipped.** A trigger that arrives while
   another pass is running returns immediately
   (`cloud-tasks-outbox.dispatcher.ts:24`), so its event can wait up to 15
   minutes for the repair job.
5. **Three event types have no consumer.** `REFUND_APPROVAL_REQUIRED`,
   `PAID_ORDER_INVENTORY_EXCEPTION`, and `AGENT_RETAIL_PRICE_CLAMPED` are missing
   from `OUTBOX_EVENT_TYPES`. They stay `PENDING` forever and will trip the
   stuck-outbox check.
6. **The database tests are mostly broken.** 24 of 66 fail at `bb65502`,
   including every order test. At least 18 of these are test setup errors, not
   product bugs: adding one missing provider made 12 of 13 order tests pass,
   and the thirteenth was problem 1. **Fixed in Phase 1.** The repaired tests
   exposed problem 7.
7. **An accepted refund can be marked failed.** If the outbox claim
   is released while a refund is being submitted, Paystack accepts the refund
   but the handler's catch-all then sets it to `FAILED`
   (`apps/api/src/refunds/refund-outbox.handler.ts:125`). Nothing reconciles a
   `FAILED` refund, so the record stays wrong. A duplicate task or an expired
   lease can release the claim. The delivery handler has the same shape and
   marks a sent voucher message `UNKNOWN`.
8. **Agents never receive withdrawal codes.** The SMS goes to an empty number
   (`normalized: ''` in `apps/api/src/agent-access/agent-auth.service.ts:94`), so
   no agent can withdraw in production.
9. **The refund and exception endpoints return 500.** Listing or approving
   refunds, and listing or refunding unfulfillable orders, fail as soon as there
   is one to show, because `BigInt` amounts cannot be turned into JSON. An
   approval is still saved and sent to Paystack before the error. A second refund
   request for one order also returns 500. The admin app has no screen for either
   list yet.
10. **Rate limits are not the declared ones.** Three modules each configure the
    global limiter and one wins, so every limited route allows 10 requests a
    minute. The storefront checks an order's status every 5 seconds, or 12 times
    a minute, so one waiting buyer exceeds it. With problem 2, all buyers share
    those 10.
11. **Agents with longer names cannot withdraw.** The account name and masked
    phone are saved together in a 32-character column
    (`withdrawal.destination_mask`), so a name over 13 characters returns 500.
12. **Provider messages reach callers**, such as `hubtel http 500 {}`.
13. **Storefront details are not checked.** `javascript:alert(1)` is accepted as
    a logo address, and any text as a theme or WhatsApp number.
14. **A price change that overlaps a scheduled one returns 500** instead of 409.
15. **Large voucher batches are refused.** The request limit is 100 KB, about
    2,000 vouchers.
16. **A mistyped Mobile Money number looks like an outage.** That, an unknown
    network, or a wrong merchant code returns 502 instead of 400.
17. **A payout can go to another account than the approved one.** If the agent
    changes the payout account between asking and approval, the money goes to
    the new one, while the withdrawal still shows the old one.

The Go service fixes all of them. Problem 6 was in the NestJS tests.

## Target design

```text
web apps (server side) ──HTTPS──┐
Paystack webhooks ──────HTTPS───┤
                                ▼
                 ┌──────────────────────────────┐
                 │ dashchecker (one Go process) │
                 │  HTTP API                    │──▶ Paystack, Hubtel, Loops
                 │  outbox worker               │
                 │  scheduled reconcilers       │
                 └──────────────┬───────────────┘
                                ▼
                       PostgreSQL (Supabase)
```

### One binary

`serve`, `migrate`, `seed`, `bootstrap-admin`, `job <name>` (manual run), and
`healthcheck` (the image has no shell or curl).

### Dependencies

Use the standard library for routing, JSON, logging, crypto, and provider HTTP
calls. Add only:

- `pgx`: PostgreSQL driver and pool
- `go-webauthn`: administrator passkeys
- `golang.org/x/crypto/acme/autocert`: optional built-in HTTPS
- `sqlc`: build-time only; generates typed code from plain SQL

No ORM, web framework, dependency-injection container, or Google SDK.

### Code layout

Keep the ownership boundaries in `docs/architecture/modules.md`. Build in
`apps/api-go`, then rename to `apps/api` at cutover.

```text
cmd/dashchecker/     subcommands and wiring
internal/platform/   config, db, httpx, crypto, ratelimit, outbox, schedule
internal/<domain>/   identity, agents, catalog, pricing, inventory, orders,
                     payments, delivery, wallet, withdrawals, refunds,
                     recovery, reporting
migrations/          SQL, embedded in the binary
```

A thin `package.json` keeps `pnpm dev`, `build`, and `lint` working through
Turborepo.

### HTTP contract

Keep all 77 routes, status codes, and JSON shapes, so web app changes stay
small. Watch for:

- errors are `{statusCode, message, error}`, and `message` is an array for
  validation failures;
- some endpoints return money as numbers and others as strings, so match each
  one;
- unknown request fields are rejected;
- dates are ISO 8601 with milliseconds.

### Database

- PostgreSQL remains the source of truth. Keep every table, check, exclusion
  rule, and append-only trigger.
- Replace the 33 migrations with one baseline. Prove it by diffing schema dumps;
  only intended differences may remain.
- Drop the `QUEUED` outbox state, which only existed for Cloud Tasks.
- **Checkout and payment acceptance**: read-committed with explicit row locks,
  taken in one documented order. `database-constraints-and-indexes.md` already
  allows locking or serializable.
- **Withdrawals**: lock the wallet row before computing the balance.
- Retry serialization and deadlock errors with jitter in one shared helper.
  Never call a provider inside a transaction.
- Batch statements. The measured checkout transaction takes about 24 round
  trips; target 8 or fewer. This shortens lock time, and matters most when the
  database is on another machine.
- Pool of at most 5 connections, prepared statements on. Use Supabase's direct
  or session connection, not the transaction pooler.

### Background work

One process replaces Cloud Tasks, the task consumer, seven Cloud Run Jobs, and
Cloud Scheduler.

- **Outbox**: a commit signals the worker immediately. Signals coalesce but are
  never dropped (fixes problem 4). Otherwise the worker sleeps until the next
  event is due, at most 30 seconds, so idle CPU stays near zero.
- **Safety**: keep leases and `SKIP LOCKED`, so a crash or two overlapping
  containers during a deploy cannot double-process work.
- **Retries**: exponential backoff, ten attempts, then `FAILED` with an alert.
- **Reconcilers**: keep today's schedules, plus one pass at startup to catch up
  after downtime.
- **Unhandled event types** become explicit administrator alerts, and a test
  fails if any emitted type lacks a handler (fixes problem 5).

### Rate limiting

One process makes in-memory limits correct.

- Web apps forward the buyer's IP with a shared secret; the API trusts the
  header only when the secret matches. This is a small change in each app's API
  helper.
- Limit OTP requests by phone number as well as IP (fixes problems 2 and 3).
- Declare each route's limit in one table, tested against the running API (fixes
  problem 10).

### Bounded memory

- Cap request bodies: 64 KB by default, 1 MB for inventory import.
- Paginate every administration list (finding F-12).
- Run the invariant audit as SQL aggregates, instead of loading every wallet on
  each page view. With 200,000 vouchers the slowest query takes 0.1 seconds, so
  the dashboard shows a fresh result and nothing is stored.

### Security

- Keep the nine separate keys, AES-256-GCM formats, and HMAC inputs byte for
  byte. Known values from the current code become test vectors.
- `scratch` image, non-root, read-only filesystem, no Linux capabilities.
- Secrets are root-owned files mounted read-only; Secret Manager goes away.
  ADR-0012 still requires two recovery copies of the voucher master key.
- Structured logs with allowed fields only, plus a test that vouchers, PINs,
  OTPs, tokens, and full phone numbers never appear.

## What you give up

- **No redundancy.** If the server is down, checkout is down. Paystack retries
  webhooks and startup reconciliation catches up, but buyers cannot pay
  meanwhile. Use an external uptime monitor.
- **You run the server.** OS patches, firewall, secrets, and disk space become
  your job.
- **Two languages.** The web apps stay TypeScript.
- **Deploys cause a brief gap** of roughly a second while the container
  restarts.

## Phases

Each phase ends with a gate that must pass before the next begins. The NestJS
API stayed in the repository, runnable, until Phase 7.

### Phase 0: Record the decisions

Write ADR-0016. Update the affected architecture docs and the plan index.

**Gate**: product owner accepts ADR-0016. **Accepted on 2026-12-29.**

### Phase 1: Build the safety net

- Repair the 24 failing database tests against the current API.
- Build a black-box suite that talks only HTTP and SQL, with fake Paystack,
  Hubtel, and Loops servers. Cover all 77 routes, including errors.
- Record the current API's responses as the expected results.
- Add the simultaneous-checkout test.

**Gate**: the suite passes on the current API, except for the known problems
listed above, which are marked as expected failures.

**Passed on 2026-12-29.** The repaired database suite passes 67 of 67, and the
contract suite 87 of 87 with all 77 routes covered. Four deliberate breakages of
the API were each caught.

### Phase 2: Skeleton

Config, database, errors, logging, health, migrations, image, and Compose file.
CI fails if an image or memory budget is exceeded.

**Gate**: schema diff is clean and budgets pass.

**Passed on 2026-12-29.** `apps/api-go` builds the same schema as the 33 Prisma
migrations except for two intended changes: no `QUEUED` outbox state, and a
wider `withdrawal.destination_mask` (problem 11). Measured in its container:

| | Measured | Budget |
| --- | ---: | ---: |
| Image, unpacked | 12.4 MB | 30 MB |
| Image, compressed | 4.8 MB | 12 MB |
| Memory, idle | 12 MB | 20 MB |
| Memory, peak under load | 19 MB | 48 MB |
| Start to first healthy response | 20 ms | 100 ms |
| CPU per 1,000 requests | 0.13 s | 0.15 s |

These will grow as the later phases add code. CI fails on the image and memory
budgets; it only reports the last two, because shared build machines are too
uneven. The catalog route was moved here from Phase 3 to give the load test a
real query. `job` and `bootstrap-admin` come with the phases that need them.

### Phase 3: Identity, agents, catalog, pricing

Sessions, OTP, passkeys, onboarding, storefronts, pricing, request validation,
body size limits, and rate limits.

**Gate**: contract tests pass, and passkey enrollment and login work on a real
device.

**Passed on 2026-12-29.** The product owner confirmed passkey enrollment and
login on a real device. The Go service passes
the five contract files for these routes. Passkey enrollment and login, and
agent registration, also work through the real web apps with a browser's virtual
passkey. The image grew to 14.9 MB (6.2 MB compressed), idle memory to 14 MB,
and peak memory to 21 MB.

Moved to Phase 5, because they need its routes or the outbox worker: rate limits
for buyers, and the background work that applies a scheduled price. Until then a
scheduled price takes effect on time, but agents' retail prices outside the new
range are not adjusted. Order lists and sales summaries came forward from Phase
5, because the agent dashboard needs them.

### Phase 4: Inventory and voucher encryption

**Gate**: each implementation decrypts what the other encrypted.

**Passed on 2026-12-29.**

- **NestJS reads Go**: both APIs run on one database that NestJS created. A
  buyer gets the right vouchers from NestJS after Go imported them. Each API also
  finds duplicates of the other's vouchers, and 18 read endpoints answer alike.
- **Go reads NestJS**: Go decrypts a batch written by the NestJS import code,
  kept as a test file. Phase 5 adds the route that shows this over HTTP.

A batch may hold 10,000 vouchers. Importing one takes about 0.7 seconds and
raises memory to about 35 MB. Whole batches take turns, because four at once
came close to the container's 64 MB.

### Phase 5: Checkout, payments, outbox, delivery

**Gate**:

- 20 simultaneous checkouts all succeed with enough stock;
- the last voucher is never sold twice;
- duplicate and out-of-order webhooks have one effect;
- killing the process at each step loses no paid order or message.

**Passed on 2026-12-30.** The tests are in `cmd/dashchecker/sales_test.go` and
`crash_test.go`, next to the contract files `orders`, `load`, and
`scheduled-prices`.

- **Crowds**: 20 buyers at once all succeed, also when the stock is exactly 20.
  Ten buyers after the last voucher give one sale and nine clear refusals.
- **Webhooks**: success, failure, and unknown events in random order, repeated,
  and together leave one sale and one wallet credit. Two payments for one order
  at the same moment give one sale and one refund request.
- **Crashes**: a test kills the real process at each of about 100 database
  messages from checkout to delivered vouchers, once before the message arrives
  and once after. All 200 purchases finished with one sale, one credit, and
  every voucher sent.
- **Both APIs**: each finishes orders that the other started, and both show the
  same vouchers for them.
- **Browser**: a purchase through the real storefront shows the PIN and sends the
  SMS. Paystack and Hubtel were stand-ins; the sandbox run is in Phase 7.

The image is 15.4 MB (6.3 MB compressed), with 17 MB of idle memory and 22 MB at
peak. The checkout transaction takes six round trips, and the whole request nine.

These things differ from the NestJS API on purpose:

- **Vouchers another buyer may give back**: checkout tries again for a moment
  instead of reporting that nothing is left.
- **Abandoned starts**: a payment that never opened at Paystack gives its
  vouchers back as soon as another buyer needs them.
- **Late payments**: if an earlier payment succeeds after a retry, the order uses
  the vouchers held for the retry.
- **Wrong amounts**: a payment with another amount or currency sells nothing,
  raises one alert, and is checked again every hour.
- **Fewer events**: `PAYMENT_INITIALIZATION_REQUESTED` and
  `RESERVATION_EXPIRY_DUE` are no longer written, because the payment records
  say what is due.
- **Resent messages**: if the process dies after a provider accepted a message
  but before that is saved, the buyer gets the same message twice. The other
  choice is that some buyers get none. A provider's unclear answer is still never
  followed by a resend; it raises an alert.

Alerts go to the error log. They also go to one owner by email once
`ALERT_EMAIL` and `LOOPS_ALERT_TRANSACTIONAL_ID` are set, at most one email per
kind of problem every 15 minutes.

Moved to Phase 6 with their routes: voucher recovery by phone and its rate
limits. Refund requests are recorded and raise an alert, but nobody can approve
them in this service before then.

### Phase 6: Wallet, withdrawals, refunds, recovery, reporting

**Gate**: concurrent withdrawals cannot overspend, the full contract suite
passes, and all invariants hold after a randomized run.

**Passed on 2026-12-30.** The new tests are in `cmd/dashchecker`:
`payouts_test.go`, `random_test.go`, `recovery_test.go`, and `crash_test.go`.

- **Overspending**: 12 withdrawals at once, with a sale and a rejection at the
  same moment, never take more than the balance. This was repeated 20 times.
  Without the wallet lock the same test fails.
- **Contract suite**: all 110 tests pass on the Go service, and every route is
  covered.
- **Randomized run**: buyers, agents, staff, Paystack, and the clock act at
  random and together, while half of the transfer and refund calls are refused or
  lose their answer. Afterwards our books match what the stand-in for Paystack
  paid. 18 runs in a row passed.
- **Crashes**: the process was killed about 330 times during a withdrawal and a
  refund, before and after each database message. Nobody was paid twice, and
  nothing was left unfinished.
- **Both APIs**: Go pays a withdrawal that was requested from NestJS, and the
  wallet pages answer alike.
- **Browser**: setting a payout account, withdrawing, approving, and recovering
  vouchers work through the real web apps. Paystack and Hubtel were stand-ins.

The image is 15.7 MB (6.5 MB compressed), with 17 MB of idle memory and 22 MB at
peak.

These things differ from the NestJS API on purpose:

- **Unclear transfers**: when Paystack's answer is lost, the same transfer is
  sent again under the same reference after ten minutes, which Paystack pays at
  most once.
- **Unclear refunds**: Paystack would make a repeated refund twice. So the
  service first looks for the refund at Paystack. If it cannot be found for an
  hour, it becomes `FAILED` with an alert, and an administrator approves it
  again.
- **Transfers that change later**: a transfer that is paid after Paystack said it
  failed is booked and raises an alert, because the agent may owe that money. A
  paid transfer is checked for a week in case the money comes back.
- **Wrong amounts**: a transfer with another amount books nothing and raises an
  alert.
- **Refunded orders**: an order without vouchers becomes `REFUNDED` once the
  money is back.
- **Recovery**: at most ten codes an hour for one order. The answer does not tell
  whether an order exists.
- **Daily check**: the records are checked every day, with an alert when they do
  not add up.

Migration `0002` adds `withdrawal.transfer_recipient_id` for problem 17.

**Added afterwards** (2026-12-30), after the product owner's decisions below:

- Agents are paid only to their registered number, in both APIs.
- An administrator can start a manual payout from the agent's page. It is part of
  the overspending test and the randomized run. Migration `0003` allows
  a payout without a Mobile Money network.
- The admin app has a Refunds page. `GET /v1/admin/refunds?all=true` also returns
  the refunds that were already approved.

Manual payouts and that filter exist only in the Go API, so the Refunds page
needs it too: NestJS still has problem 9.

### Phase 7: Cut over

- Start with an empty database: run `migrate`, `seed`, and `bootstrap-admin`.
- Deploy to the server and complete one sandbox purchase, refund, withdrawal,
  and voucher recovery through the real web apps.
- Test a database restore and a voucher decryption from the recovery key.
- Soak for 24 hours within the memory budget.
- Remove the NestJS code, `deploy/gcloud`, `cloudbuild.yaml`, and the Cloud
  Tasks settings.

**Gate**: product owner accepts the sandbox run. Live Paystack keys stay behind
the existing launch gates.

**Done on 2026-12-30:**

- `apps/api-go` became `apps/api`. The NestJS code, Prisma, `deploy/gcloud`,
  `cloudbuild.yaml`, and the Cloud Tasks settings are gone, which also removed
  549 npm packages.
- The contract suite tests the Go service alone, with stricter checks, and
  takes 7 seconds.
- `pnpm dev` starts the database, the API, and the web apps together.
- The deployment was rehearsed with the image and `compose.yml` on an empty
  database, with stand-in providers: migrate, seed, first administrator, and a
  sale. A backup was restored on another PostgreSQL server. Its vouchers could
  be read with the saved keys and not with a wrong key, and the records added
  up.
- A one-hour soak made 6,674 sales and 266,960 reads without a failure. Memory
  stayed under 26 MB and did not grow after the first minutes.

**Not done:** the server, the sandbox run through the real providers, and the
24-hour soak. The [deployment to-do](../docs/planning/deployment-todo.md) lists
the steps.

## Open questions

Defaults apply unless the product owner says otherwise.

| Question | Default | When needed |
| --- | --- | --- |
| Where does PostgreSQL live? | Stay on Supabase, with the server in a nearby region. Running it on the same server is cheaper and faster, but you own backups. | Phase 2 |
| Who handles HTTPS? | The Go binary, which avoids a second container. Use a reverse proxy instead if other sites share the server. | Phase 2 |
| Where do the web apps run? | Unchanged. Only their API address and forwarded-IP header change. | Phase 3 |
| Who receives failure alerts, and how? | Email to one owner. Built in Phase 5, but postponed on 2026-12-30: it needs the address and an email template in Loops. Until then alerts are only in the logs. See the [deployment to-do](../docs/planning/deployment-todo.md). | Later |

Decided on 2026-12-30:

| Question | Decision |
| --- | --- |
| Where may an agent's money go? | Only to the agent's registered number. An administrator can pay another way by hand ([ADR-0017](../docs/decisions/ADR-0017-administrator-started-manual-payouts.md)). |
| Who handles refunds and paid orders without vouchers? | Administrators, on the new Refunds page of the admin app. |
| Does any NestJS database hold real data to keep? | No. The Go service starts with an empty database. |
