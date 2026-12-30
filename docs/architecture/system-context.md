# System context and application architecture

Status: Accepted direction  
Last updated: 2026-12-30

## Architecture style

Dashchecker is a modular monolith. Business capabilities are Go packages with
explicit ownership and interfaces, and they deploy as one process that serves
HTTP, does background work, and runs scheduled work
([ADR-0016](../decisions/ADR-0016-run-the-api-as-one-small-go-service.md)).

Microservices are not an MVP goal. A module is extracted only when measured
scale, security isolation, failure isolation, or team ownership justifies the
operational cost.

## Deployable applications

### Storefront

`apps/storefront` is the Next.js application for buyers:

- public agent-attributed storefronts,
- guest web checkout,
- payment status and retry, and
- buyer voucher recovery.

### Agent web

`apps/agent` is the Next.js application for the authenticated agent portal.

### Administration web

`apps/admin` is the Next.js application for:

- Administrator workflows,
- Support investigation and complaint intake,
- operational dashboards and queues,
- inventory and pricing operations,
- withdrawal, refund, and dispute operations, and
- audit and reconciliation views.

### API

`apps/api` is the Go service that owns:

- authentication and authorization,
- product and financial business rules,
- database transactions,
- web checkout behavior,
- provider integrations and webhooks,
- administration commands,
- audit records, and
- query APIs for the web applications.

The Next.js applications do not independently calculate prices, balances,
payment outcomes, inventory allocation, or permissions.

The same process also does the work that must not hold up a request:

- transactional outbox records,
- SMS and email delivery,
- payment, transfer, and refund checks with Paystack,
- scheduled prices, and
- the daily integrity check.

## Supporting infrastructure

- PostgreSQL — canonical transactional and reporting source records
- Private object storage — complaint evidence and generated exports
- Key and secret management — voucher encryption and provider credentials
- Central observability — structured safe logs, metrics, traces, and alerts

The current lean baseline uses Supabase for PostgreSQL only, one small server for
the API, and Google Cloud for private object storage. Voucher key wrapping uses the application-held
master-key design in ADR-0012. See
[Lean Supabase and Google Cloud infrastructure](lean-infrastructure-and-costs.md).
SMS goes through Hubtel and email through Loops.

## Context diagram

```mermaid
flowchart LR
    Buyer[Guest Buyer] --> Storefront
    Agent[Agent] --> AgentWeb[Agent Web]
    Admin[Administrator] --> AdminWeb[Admin Web]
    Support[Support] --> AdminWeb

    Storefront --> API[Go API]
    AgentWeb --> API
    AdminWeb --> API

    API --> DB[(PostgreSQL)]
    API <--> Paystack
    API --> Hubtel[Hubtel SMS]
    API --> Loops[Loops email]
```

## Trust boundaries

- Browser requests are untrusted.
- Provider webhooks are untrusted until authenticated and matched to expected
  records.
- Next.js applications cannot bypass API authorization.
- Object-storage links are private and short-lived.
- Support and Administrator access is least privilege and audited.
- Database access does not imply permission to decrypt voucher secrets.

## Next.js implementation rule

Before changing either Next.js application, implementation agents must read the
relevant documentation in `node_modules/next/dist/docs/` because the repository
uses Next.js 16.2 and its APIs and conventions may differ from older versions.
