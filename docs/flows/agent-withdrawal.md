# Agent withdrawal flow

Status: Confirmed product flow  
Last updated: 2026-12-30

## Preconditions

- The agent is signed in and not blocked from withdrawals.
- The destination is the agent's registered Ghana Mobile Money number.
- The Mobile Money network is selected.
- Wallet balance is positive.
- Withdrawable funds cover the net payout and GHS 1 fee.
- The payout is at least GHS 10 and no more than the effective Dashchecker and
  provider limit.

## Request

1. Enter the desired net payout.
2. Show the GHS 1 fee and total wallet reduction.
3. Show the masked registered Mobile Money destination and selected network.
4. Require a fresh Dashchecker SMS OTP.
5. Recheck available funds and request eligibility.
6. Create the withdrawal and atomically place a hold for payout plus fee.
7. Notify the agent that the request awaits Administrator approval.

## Administration

1. Administrator reviews agent, destination, amount, fee, wallet, reversal
   exposure, and relevant history.
2. Administrator approves or rejects with a reason.
3. Rejection releases the hold and notifies the agent.
4. On approval the Administrator chooses the payout method per withdrawal:
   - **Paystack transfer** queues the request for provider initiation below.
   - **Manual payout** moves the withdrawal to
     `AWAITING_MANUAL_PAYMENT`, keeps the hold active, and waits for the
     Administrator to pay out of band and confirm payment here.
5. Approval revalidates the request immediately before provider initiation.
6. If a new reversal makes funds insufficient, cancel and release the hold.
7. Otherwise, create or reuse the Paystack Mobile Money recipient.
8. Initiate the transfer using a unique reference.
9. Complete Paystack's merchant transfer OTP.

## Manual payout confirmation

A manually approved payout keeps its wallet hold until the Administrator records
the payment:

1. The Administrator pays the agent out of band (for example Mobile Money to the
   registered destination, or cash).
2. In the administration UI the Administrator opens the manual payout and:
   - enters a transaction reference,
   - types the exact net payout amount shown on the request, and
   - optionally adds a note.
3. Dashchecker atomically appends the `PAYOUT_DEBIT` and `PAYOUT_FEE_DEBIT` ledger
   entries, consumes the hold, marks the withdrawal `SUCCESS`, and records a
   `WITHDRAWAL_MANUAL_PAID` audit event with the reference, note, and actor.
4. Confirmation is idempotent: retries and double clicks cannot post debits
   twice.

An Administrator may instead cancel an `AWAITING_MANUAL_PAYMENT` withdrawal with
a recorded reason, which releases the hold and marks the withdrawal `CANCELLED`.

Manual payout reversals are not yet supported; a confirmed manual payout is
terminal. See ADR-0014.

## Payout started by an Administrator

An Administrator can pay an agent who cannot use this flow. See
[ADR-0017](../decisions/ADR-0017-administrator-started-manual-payouts.md).

1. The Administrator opens the agent's page and starts a manual payout with the
   amount, how the agent is paid, and a reason. No request, SMS code, or Paystack
   is involved.
2. Dashchecker checks the agent's status and balance, holds the amount plus fee,
   and creates the withdrawal in `AWAITING_MANUAL_PAYMENT`.
3. The Administrator pays the agent, and then confirms or cancels as above.

## Provider processing

- Retain the hold for every non-terminal status.
- On success, append payout and fee debits and release the hold atomically.
- On failure, release the hold atomically.
- On reversal before debits, release the hold.
- On reversal after debits, append compensating credits for returned funds.
- Reconcile missing webhooks through Paystack transfer verification.

Every provider transition is idempotent.

## Negative balance

If a sale-payment reversal arrives after Paystack processing began, do not
pretend the transfer can be cancelled. Let it reach a terminal status.

If it succeeds and the reversal exceeds remaining funds:

- allow the wallet balance to become negative,
- set withdrawable funds to zero,
- alert Administrators,
- block additional withdrawal requests, and
- apply future sale credits against the negative balance.

New sales are not automatically suspended.

## External constraints

As of 2026-07-30, Paystack documents:

- Ghana Mobile Money transfer support,
- GHS 10 minimum and GHS 50,000 maximum single transfers,
- a GHS 1 successful Mobile Money transfer fee,
- unique transfer references,
- webhook-based final status, and
- merchant transfer OTP or other configured transfer approval.

These are external constraints, not permanent Dashchecker constants. Verify them
before launch and monitor them for change.

Official references:

- https://paystack.com/docs/transfers/single-transfers/
- https://paystack.com/docs/transfers/
- https://support.paystack.com/en/articles/2132866
- https://support.paystack.com/en/articles/2130370
