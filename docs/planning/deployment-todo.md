# Deployment to-do

Status: Open. The service is ready; the server and provider accounts are not.
Last updated: 2026-12-30

[Hosting Dashchecker](../hosting.md) explains the whole setup. The commands are in the [API README](../../apps/api/README.md#run-it-on-a-server).
Everything here was rehearsed with the real image and stand-in providers, except
where an item says otherwise.

## Before the sandbox run

- [ ] A server with 1 CPU and 512 MB of memory or more, near the database, with
      ports 80 and 443 open and Docker installed. The API is limited to 64 MB.
- [ ] A domain for the API, and one for each web app. The storefront also needs
      every subdomain, with a wildcard certificate.
- [ ] An empty PostgreSQL 17 database. Use a direct or session connection, not a
      transaction pooler.
- [ ] New keys, and two copies of them away from the server and away from the
      database backups. If they are lost, nobody can read the vouchers.
- [ ] A Paystack test key, with the webhook pointed at
      `https://<api domain>/v1/payments/paystack/webhook`.
- [ ] Hubtel and Loops accounts, and a published voucher email in Loops.
- [ ] The three web apps deployed with the API's address and the shared
      `DASHCHECKER_WEB_APP_SECRET`.

## The sandbox run

For test payments, set `APP_ENV=development` and use the test key. The service
refuses a test key in production.

- [ ] Migrate, seed, start, and enroll the first administrator with a passkey.
- [ ] In the web apps: import vouchers, register an agent, and buy one voucher.
- [ ] Refund a payment.
- [ ] Withdraw an agent's earnings, and make one manual payout.
- [ ] Recover vouchers as a buyer.
- [ ] Restore a backup into another database and reveal its vouchers with the
      saved keys.
- [ ] Leave it running for 24 hours and check that memory stays under 64 MB.
- [ ] The product owner accepts the run.

## Going live

- [ ] The [compliance and launch gates](compliance-launch-gates.md) are closed.
- [ ] Switch to an empty production database, `APP_ENV=production`, and the live
      Paystack key.
- [ ] Daily database backups, and a date for the next restore test.
- [ ] Someone looks for `alert` lines in the logs every day, until the next item
      is done.

## Later

- [ ] Email failure alerts to one owner. The code is ready; it needs
      `ALERT_EMAIL` and a Loops template.
