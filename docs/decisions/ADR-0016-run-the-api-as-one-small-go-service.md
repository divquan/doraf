# ADR-0016: Run the API as one small Go service

Status: Proposed
Date: 2026-12-29

The product owner chose the runtime, hosting, process model, and one-step
cutover on 2026-12-29. This record becomes Accepted when the product owner
accepts it as written. Nothing described here is deployed yet; the NestJS API
remains the running code until Phase 7 of
[Plan 005](../../plans/005-rewrite-api-in-go.md).

## Context

The API should run from one small image and use minimal resources.

The current design needs an API service, a private task consumer, seven
scheduled jobs, a task queue, and a scheduler. Its image is 1.71 GB. The API
uses 157 MB of memory when idle and 388 MB after 10,000 requests. A throwaway Go
binary serving one of the same endpoints from the same database was an 18 MB
image and used 9 MB idle and 18 MB after the same load.

No customer data or live money exists yet, so the change does not need a
gradual migration.

## Decision

Rewrite the API in Go as one static binary in one container on a small
always-on server.

- **One process** serves HTTP, dispatches the transactional outbox, and runs the
  scheduled reconcilers. There is no external queue, scheduler, or separate
  worker.
- **PostgreSQL remains the source of truth.** Use the `pgx` driver with
  hand-written SQL, and plain SQL migrations embedded in the binary. Every
  table, check, exclusion rule, and append-only trigger stays.
- **The HTTP contract stays.** Routes, status codes, and JSON shapes do not
  change, except where Plan 005 lists a known problem to fix.
- **Checkout and payment acceptance** use read-committed transactions with
  explicit row locks taken in one documented order. Withdrawals lock the wallet
  row before computing the balance.
- **Secrets** are root-owned files mounted read-only into the container.
- **Dependencies** are limited to `pgx`, `go-webauthn`, and
  `golang.org/x/crypto/acme/autocert`. Adding another needs a reason in review.
- **Budgets** are enforced in CI: 30 MB image unpacked, 12 MB compressed,
  20 MB memory idle, 48 MB under load, with a 64 MB container limit.

Supabase PostgreSQL, the web applications, and Google Cloud Storage for future
evidence and exports are outside this decision and stay as they are.

## Consequences

- One thing to deploy, monitor, and pay for.
- **No redundancy.** If the server is down, checkout is down. Reconcilers run at
  startup to catch up, and Paystack retries webhooks, but buyers cannot pay in
  the meantime. An external uptime monitor is required before launch.
- The operator owns operating-system patches, firewall rules, disk space, and
  secret files on the server.
- A deployment interrupts service for about a second.
- In-memory rate limits become correct because there is one process. Running a
  second copy would require a shared limiter first.
- Leases and `SKIP LOCKED` claims stay, so a crash or two overlapping
  containers cannot process the same work twice.
- The repository holds two languages. The web applications stay TypeScript.
- Money, voucher, and wallet logic is ported, which is high risk. The
  [contract suite](../../packages/api-contract/README.md) must pass against
  both implementations before cutover.
- Encryption formats, HMAC inputs, and key separation do not change.

## Supersedes

If accepted, this supersedes parts of earlier decisions:

| Decision | Superseded | Still applies |
| --- | --- | --- |
| [ADR-0004](ADR-0004-use-a-modular-monolith.md) | NestJS modules; separate worker processes | Modular monolith, module ownership, no microservices |
| [ADR-0005](ADR-0005-use-postgresql-and-prisma.md) | Prisma | PostgreSQL as the source of truth and database-enforced invariants |
| [ADR-0006](ADR-0006-use-a-transactional-outbox.md) | Separate workers; a separate durable queue | The outbox, idempotent handlers, no provider calls inside a transaction |
| [ADR-0010](ADR-0010-use-supabase-and-google-cloud-serverless.md) | Cloud Run for the API; Cloud Tasks, Pub/Sub, Scheduler, Cloud Run Jobs, Secret Manager, and Cloud Logging for the API | Supabase for PostgreSQL and its tier rules; hosting for the web applications; Cloud Storage |
| [ADR-0012](ADR-0012-use-an-application-held-voucher-master-key.md) | Secret Manager as the place the API reads its keys from | The whole key design, including two tested recovery copies |

## Alternatives considered

### Keep NestJS and trim the image

Rejected as the main approach. Removing unused dependencies would shrink the
image, but the framework, ORM, and Node.js runtime still set the memory floor.

### Lean TypeScript without NestJS or Prisma

A trial with the same endpoint gave a 192 MB image and used 64 MB idle and
83 MB after load. It keeps one language but costs several times more memory than
Go for a rewrite of similar size.

### Rust

Resource use would be similar to Go. Not selected because it would take longer
to write and be harder for others to maintain.

### Keep Cloud Run and scale to zero

Rejected by the product owner in favour of an always-on server. Outbox dispatch
and reconciliation would still need an external queue and scheduler.
