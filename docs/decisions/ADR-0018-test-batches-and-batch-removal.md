# ADR-0018: Test batches and batch removal

Status: Accepted
Date: 2027-01-01

## Context

The product owner wants to try a purchase in production with made-up vouchers.
Until now every voucher of a checker was sold in every store, oldest first, so a
real buyer could get a made-up one. Nothing could take a voucher off sale either,
although the lifecycle has a `VOID` state.

The product owner asked on 2027-01-01 for:

- a way for Administrators to take the unsold vouchers of a batch off sale for
  good, and
- test batches that only selected agents can sell.

## Decision

**Test batch.** An Administrator marks a batch as a test batch, when adding it or
later, and selects 1 to 100 agents. They can change the agents afterwards.

- Only the selected agents sell it.
- While an agent is selected for a test batch of a checker, their store sells only
  test vouchers of that checker. When those run out the store is sold out. This
  also holds for a retried payment, and for money that arrives late.
- The selected agents sell it even while the checker is not on sale, so that it can
  be tried before it opens to everyone. This follows from being selected, not from
  stock: the store is sold out, not closed, when the test vouchers run out. The
  product owner added this on 2027-01-01.
- A test batch cannot become real stock again, because that would sell made-up
  vouchers to everyone.

**Removal.** An Administrator takes a batch off sale. Its available vouchers become
`VOID` at once. A voucher reserved by then is sold if the buyer pays, and becomes
`VOID` if not. This cannot be undone. Removing a test batch ends the test, and its
agents sell real stock again.

Both need a reason and write an audit event. Support can see them but not do them.

## Consequences

- A test never uses up real stock, and a made-up voucher never reaches a buyer of
  another store. A buyer in a selected store does get one, so a test needs an
  agent whose store nobody else uses.
- A test purchase is a real one everywhere else. With a live Paystack key it takes
  real money, credits the agent's wallet, and counts in reports.
- Stock totals count available test vouchers separately. Sold, reserved, and void
  vouchers are counted together.
- Migration `0004_test_batches.sql` only adds to the database, so the previous
  version keeps working after it. That version ignores test batches, so nobody
  should create one until it has stopped.

- Stopping the sale of a checker does not stop its tests. Taking the test batch off
  sale does.

## Alternatives considered

- Selling real stock in a selected store when the test vouchers run out: the tester
  could not tell which one they got.
- A switch on the agent instead of the batch: testing one checker would stop real
  sales of the others.
- Deleting unsold vouchers: that loses the history, and would let the same voucher
  be added again.
