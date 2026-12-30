# ADR-0017: Administrator-started manual payouts

Status: Accepted
Date: 2026-12-30

## Context

Agents are paid only to the Mobile Money account on their registered number.
Both APIs nevertheless accepted any number, against
[ADR-0003](ADR-0003-restrict-agent-balance-to-earnings.md) and the wallet rules.

The product owner decided on 2026-12-30:

- payouts go only to the registered number, and
- there must be a manual way to pay an agent outside that flow.

[ADR-0014](ADR-0014-manual-payouts.md) already allows paying by hand, but only
for a withdrawal the agent asked for. An agent who cannot receive SMS codes, or
whose number has no working Mobile Money account, could not be paid at all.

## Decision

**Registered number only.** An agent chooses the network and never a number. The
API uses the registered number, and ignores accounts saved earlier for another
one.

**Manual payout.** An Administrator can start a payout on the agent's page,
without a request, an SMS code, or Paystack. They enter the amount, how the agent
is paid, and a reason.

1. Starting it puts a hold on the wallet for the amount plus the GHS 1 fee, and
   creates a withdrawal in `AWAITING_MANUAL_PAYMENT`.
2. The Administrator pays the agent.
3. They confirm it with a reference and the exact amount, or cancel it. Both work
   as in ADR-0014.

The limits stay those of any withdrawal: GHS 10 to GHS 50,000, no more than the
withdrawable balance, and an active agent. An agent can have one open manual
payout at a time, so a double click cannot pay twice.

Starting a payout writes a `MANUAL_PAYOUT_STARTED` audit event with the reason,
the amount, and how the agent is paid. Support cannot do it.

## Consequences

- This is the only way for money to reach an agent somewhere else than their
  registered number, and always through an Administrator.
- One Administrator can start and confirm the same payout. The audit history
  shows both steps.
- `withdrawal.network` is `OTHER` for these payouts, and `destination_mask` holds
  the Administrator's description. The agent sees that description, the reason,
  and the reference in their payout history.
- Only the Go API has the endpoints:
  `GET /v1/admin/agents/{agentId}/wallet` and
  `POST /v1/admin/agents/{agentId}/manual-payouts`.

## Alternatives considered

- Recording a payment after it was made, in one step: the balance could be gone
  by then. Holding the money first cannot overspend.
- Letting an Administrator enter another Mobile Money number for Paystack: that
  brings back payouts to third parties.
- Crediting or debiting the wallet directly: not allowed by the
  administration rules.
