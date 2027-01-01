# Hosting Dashchecker

Status: Proposed. The API and its database are not deployed yet. The three web
apps already build on the owner's Vercel account, and need the API's address.
Last updated: 2026-12-30

This page is for the person who will host Dashchecker. It says what runs, how it
should be set up, and what to confirm before you take the job. The last section
is the list of questions to answer.

## What there is to host

| Part                          | What it is                                                                        | Address (example)                                                   | Needs                  |
| ----------------------------- | --------------------------------------------------------------------------------- | ------------------------------------------------------------------- | ---------------------- |
| Storefront, `apps/storefront` | Next.js. Buyers shop here                                                         | `dashchecker.example`, `www.` and **every** `*.dashchecker.example` | About 250 MB of memory |
| Agent portal, `apps/agent`    | Next.js. Agents run their store                                                   | `agent.dashchecker.example`                                         | About 250 MB           |
| Administration, `apps/admin`  | Next.js. Staff run the business                                                   | `admin.dashchecker.example`                                         | About 250 MB           |
| API, `apps/api`               | One Go program in one 16 MB image. It also does all background and scheduled work | `api.dashchecker.example`                                           | 64 MB, always on       |
| PostgreSQL 17                 | The only place where data is kept                                                 | Private                                                             | Daily backups          |

There is no queue, cache, or separate worker. The web apps keep nothing on disk
and never touch the database: they only call the API.

```mermaid
flowchart LR
  buyer([Buyer]) --> storefront[Storefront]
  agent([Agent]) --> portal[Agent portal]
  staff([Staff]) --> admin[Administration]
  storefront --> api[API]
  portal --> api
  admin --> api
  api --> db[(PostgreSQL)]
  api <--> paystack[Paystack: payments and payouts]
  api --> hubtel[Hubtel: SMS]
  api --> loops[Loops: email]
```

## Recommended setup

| Part           | Where                                             | Why                                                                                                      |
| -------------- | ------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| API            | One small always-on Linux server with Docker      | Decided in [ADR-0016](decisions/ADR-0016-run-the-api-as-one-small-go-service.md). `compose.yml` is ready |
| PostgreSQL     | Supabase Pro, in the region nearest to the server | Backups are handled. The API must be close to it, because one purchase makes several round trips         |
| Three web apps | Vercel                                            | The three projects exist there and build every push. It can serve a wildcard domain                      |

So the work is mostly the server, the database, the domain, and the settings.
Vercel's free plan does not allow commercial use. Set the region of its functions
near the API too. Every push to `main` updates the production deployments. They cannot sign
anyone in or sell anything until the API runs and its address is set.

**The other option is one server for everything**, with 2 CPUs and 4 GB of
memory. It has a single bill, but more work and more to look after:

- The web apps have no Dockerfile yet. Someone has to write three.
- A reverse proxy must handle HTTPS for all addresses, with a wildcard
  certificate through a DNS challenge. Leave `TLS_DOMAINS` empty, and change
  `ports` in `compose.yml` so that the API does not take ports 80 and 443.
- Building the web apps takes more memory than running them, so build somewhere
  else.

Google Cloud Run was the earlier plan for the web apps. It suits the agent portal
and administration, but its simple domain mapping does not do wildcard
certificates, so the storefront would need a load balancer as well.

### Cost

Check these with the providers before you agree a price.

| Item                              | Per month                                                        |
| --------------------------------- | ---------------------------------------------------------------- |
| Supabase Pro                      | $25                                                              |
| Vercel Pro                        | $20 for each member                                              |
| Small server                      | Depends on the provider. 1 CPU and 1 GB is plenty to run the API |
| Domain, SMS, email, Paystack fees | Separate                                                         |

## Six things that go wrong easily

1. **Shops are subdomains.** Every agent gets `name.dashchecker.example`, so the
   storefront needs a wildcard DNS record and a wildcard certificate. On Vercel
   that means moving the domain's nameservers there, or delegating the
   certificate check. `agent`, `admin`, and `api` need their own records.
2. **Run one API only.** Do not scale it to two copies. Rate limits are kept in
   its memory.
3. **Do not use a transaction pooler for the database.** Use the direct address or
   a session pooler. The database user must be able to create the extensions
   `btree_gist` and `pgcrypto`.
4. **The web apps trust the last address in `X-Forwarded-For`.** It must be the
   visitor's own. If a CDN or a second proxy stands in front, change
   `callerHeaders` in each web app first, or everybody shares one rate limit.
5. **`NEXT_PUBLIC_` settings are fixed when an app is built.** Build again after
   changing one.
6. **Losing the encryption keys loses every voucher.** There is no way back. They
   need two copies away from the server and away from the database backups.

Choose the domain before the first administrator signs in. Passkeys belong to a
domain, so changing it later means enrolling all staff again.

## Settings

The API's settings, and the exact commands to install it, are in the
[API README](../apps/api/README.md#run-it-on-a-server). It refuses to start with a
wrong setting, and lists everything that is wrong at once.

If your host builds the image from GitHub, give it the Dockerfile
`apps/api/Dockerfile`, port `8080`, and the health check `/health/ready`. The build
starts at the root of the repository. Run `migrate` and `seed` on the database
before the first deployment, because the API does not start without its tables.
Later versions update the database themselves when they start.

For the example domain:

```ini
APP_ENV=production
TLS_DOMAINS=api.dashchecker.example
DASHCHECKER_STOREFRONT_URL=https://dashchecker.example
INTERNAL_AUTH_RP_NAME=Dashchecker
INTERNAL_AUTH_RP_ID=admin.dashchecker.example
INTERNAL_AUTH_ORIGIN=https://admin.dashchecker.example
PAYSTACK_MODE=live
PAYSTACK_GUEST_EMAIL_DOMAIN=dashchecker.example
```

For test payments, use `APP_ENV=development`, `PAYSTACK_MODE=sandbox`, and a
Paystack test key.

| Web app setting                                                                      | Storefront | Agent | Admin |
| ------------------------------------------------------------------------------------ | ---------- | ----- | ----- |
| `DASHCHECKER_API_URL`, such as `https://api.dashchecker.example/v1`                  | yes        | yes   | yes   |
| `DASHCHECKER_WEB_APP_SECRET`, the same value as in the API                           | yes        | yes   | yes   |
| `DASHCHECKER_STOREFRONT_URL`, such as `https://dashchecker.example`                  | yes        | yes   |       |
| `NEXT_PUBLIC_DASHCHECKER_STOREFRONT_URL`, the same                                   |            | yes   |       |
| `NEXT_PUBLIC_DASHCHECKER_AGENT_WEB_URL`, such as `https://agent.dashchecker.example` | yes        |       |       |

Each web app is built from the root of the repository with pnpm, for example
`pnpm turbo build --filter=storefront`, and started with `pnpm start` in its own
folder. Paystack must send its webhook to
`https://api.dashchecker.example/v1/payments/paystack/webhook`.

## Who holds what

This system takes payments, pays agents, and stores vouchers that are worth money.
Whoever controls the server can read all of it. So:

- The owner opens every account in their own name: domain, server, database, web
  host, Paystack, Hubtel, and Loops. They then invite the person who hosts it.
- Set everything up first with Paystack **test** keys and a test database.
- For launch, use a new database, new encryption keys, and the live Paystack key.
  The owner should enter these, or be there when it happens, and keep both copies
  of the keys.
- Never send keys by chat or email, and never commit them. This repository is
  public.

## Looking after it

- **Health:** watch `https://api.dashchecker.example/health/ready` with an outside
  monitor. When the server is down, nobody can buy.
- **Problems:** look for the message `alert` in the API's logs every day.
- **New version:** back up, build the image, and start it. It updates the database
  itself. That interrupts the service for about a second.
- **Backups:** daily, with a test restore before launch and regularly after it.
- **Server:** security updates, and a firewall that opens only 80, 443, and SSH.

## Look at the code first

[Local development](development.md) starts everything on your own computer with
`pnpm install` and `pnpm dev`. It needs no accounts and moves no real money.

What has been tested: the API's tests, a rehearsal of this deployment with
stand-in providers including a backup and restore, and an hour of steady sales in
26 MB of memory. What has not: a real server, Paystack's own payment window, real
SMS and email, and 24 hours without a restart. The
[deployment to-do](planning/deployment-todo.md) is the list to work through, and
real sales also wait for the
[compliance and launch gates](planning/compliance-launch-gates.md).

## Please confirm

1. Did it start on your computer with `pnpm dev`?
2. Which setup would you use: the recommended one, or one server for everything?
   Which server provider and region?
3. Have you set up wildcard domains and certificates before?
4. Can you deploy with test keys, and complete the sandbox run in the
   [deployment to-do](planning/deployment-todo.md)?
5. How will you back up the database, and will you show a restore working?
6. Who installs updates and reacts when it is down, and how fast?
7. What does it cost: once, and per month? How long will it take?
8. Did you find anything in the code that would stop you?
