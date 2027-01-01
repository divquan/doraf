# ADR-0019: Update the database when a new version starts

Status: Accepted
Date: 2027-01-01

## Context

Merging to `main` builds an image and deploys it. The new version refused to start
until someone ran `migrate` by hand with the database address, so every release
with a migration failed first. The pipeline cannot run it, because GitHub must not
hold the production database address.

The [infrastructure baseline](../architecture/infrastructure-and-recovery.md) asks
for a restricted migration role, separate from the one that serves requests.

## Decision

`serve` applies missing migrations before it takes requests, with `DIRECT_URL` if
that is set and with `DATABASE_URL` otherwise. The product owner accepted this on
2027-01-01.

- Copies that start together take turns, and each migration is applied once.
- A migration and its record commit together. If one fails, the new version does
  not start.
- A migration waits at most five seconds for a busy table.
- A database that is up to date is not written to.
- An empty database is refused. Its address may be wrong, and a new one needs
  `seed` as well.

## Consequences

- A release needs no manual step.
- The running API holds the address of a role that may change tables. To keep that
  away from it, give `serve` a limited role, leave `DIRECT_URL` out of its
  settings, and run `migrate` before each release. That still works.
- The previous version runs while a migration is applied, and may be started again
  after it. Migrations must therefore only add, or remove what no version in use
  needs.
- A migration that takes longer than the host waits for the health check must be
  run by hand first.
- Going back to an older image does not undo a migration. Take a backup before a
  release that changes the database.

## Alternatives considered

- Running `migrate` in GitHub Actions: it would put the production database
  address in GitHub.
- A separate step in the hosting tool before the deployment: nothing in this
  repository could test it, and it would differ for each host.
