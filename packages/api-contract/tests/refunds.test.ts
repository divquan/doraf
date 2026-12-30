import assert from "node:assert/strict"
import { test } from "node:test"
import { failed } from "../src/providers.ts"
import {
  accepted,
  idempotent,
  NO_ID,
  sleep,
  testFinish,
  testKnownProblem,
  useWorld,
  type Administrator,
  type Agent,
} from "../src/world.ts"

const world = useWorld("refunds")
const { paystack, hubtel } = world.providers

let administrator: Administrator
let agent: Agent
let productId: string

test("sets up a shop", async () => {
  administrator = await world.administrator()
  agent = await world.agent()
  productId = await world.stock(administrator, "WASSCE", 12)
  await world.price(agent, productId)
  const { token } = administrator
  world.check("no refunds", await world.api.get("/v1/admin/refunds", { token }))
  world.check(
    "refunds without a session",
    await world.api.get("/v1/admin/refunds")
  )
  world.check(
    "no exceptions",
    await world.api.get("/v1/admin/orders/fulfillment-exceptions", { token })
  )
  world.check(
    "exceptions without a session",
    await world.api.get("/v1/admin/orders/fulfillment-exceptions")
  )
})

/** A buyer retries a slow payment, and then both payments succeed. */
async function excessPayment(): Promise<string> {
  const order = await world.placeOrder(agent, productId)
  const first = paystack.transaction(order.paymentReference)
  first.status = "failed"
  accepted(await world.webhook("charge.failed", first))
  const retry = accepted(
    await world.api.post(`${order.path}/retry`, undefined, {
      headers: { "x-checkout-token": order.checkoutToken, ...idempotent() },
    })
  )
  accepted(await world.pay(retry.body.payment.reference))
  accepted(await world.pay(order.paymentReference))
  await world.settle()
  return world.db.value(
    `SELECT r.id FROM refund r JOIN payment_attempt a
       ON a.id = r.payment_attempt_id WHERE a.provider_reference = $1`,
    [order.paymentReference]
  )
}

/** Approves whatever the response says: problem 9 turns it into an error. */
async function approve(refundId: string): Promise<void> {
  await world.api.post(
    `/v1/admin/refunds/${refundId}/approve`,
    { reason: "Paid twice" },
    { token: administrator.token }
  )
  await world.settle()
}

function refund(refundId: string): Promise<object[]> {
  return world.db.query(
    `SELECT state, reason, amount_minor, provider_reference IS NOT NULL AS sent,
            attempt_count, last_error IS NOT NULL AS has_error
     FROM refund WHERE id = $1`,
    [refundId]
  )
}

test("a second successful payment is held for a refund", async () => {
  const refundId = await excessPayment()
  world.checkValue("refund requested", await refund(refundId))
  world.checkValue(
    "ledger with a second payment",
    await world.db.query("SELECT type, amount_minor FROM ledger_entry")
  )
  const path = `/v1/admin/refunds/${refundId}/approve`
  const { token } = administrator
  world.check(
    "approve without a reason",
    await world.api.post(path, {}, { token })
  )
  world.check(
    "approve an unknown refund",
    await world.api.post(
      `/v1/admin/refunds/${NO_ID}/approve`,
      { reason: "Paid twice" },
      { token }
    )
  )
  const support = await world.support(administrator)
  world.check(
    "approve as support",
    await world.api.post(
      path,
      { reason: "Paid twice" },
      { token: support.token }
    )
  )
  assert.equal(paystack.refunds.length, 0, "nothing is sent before approval")

  await approve(refundId)
  world.checkValue("refund request", paystack.sent("POST /refund")[0]!.body)
  world.checkValue("refund submitted", await refund(refundId))
  world.check(
    "approve twice",
    await world.api.post(path, { reason: "Paid twice" }, { token })
  )

  paystack.refunds.at(-1)!.status = "processed"
  await world.advance(5)
  await world.running.runJob("refund-reconciliation")
  world.checkValue("refund completed", await refund(refundId))
})

test("a refused refund fails", async () => {
  await world.renewSessions()
  const refundId = await excessPayment()
  paystack.once("POST /refund", failed(400, "Transaction has been refunded"))
  await approve(refundId)
  world.checkValue("refund refused", await refund(refundId))
})

test("an uncertain refund is looked up, never sent twice", async () => {
  await world.renewSessions()
  const refundId = await excessPayment()
  const before = paystack.sent("POST /refund").length
  // Paystack makes the refund, but its answer is lost.
  paystack.once("POST /refund", "drop")
  await approve(refundId)
  world.checkValue("refund uncertain", await refund(refundId))
  const lost = paystack.sent("POST /refund").at(-1)!.body as {
    transaction: string
    amount: string
    currency: string
    merchant_note: string
  }
  paystack.refunds.push({
    id: 999_999,
    transaction_reference: lost.transaction,
    amount: Number(lost.amount),
    currency: lost.currency,
    merchant_note: lost.merchant_note,
    status: "processed",
  })
  await world.advance(5)
  await world.running.runJob("refund-reconciliation")
  await world.running.runJob("outbox-repair")
  await world.settle()
  world.checkValue("refund found", await refund(refundId))
  assert.equal(paystack.sent("POST /refund").length, before + 1)
})

/**
 * The state that work comes to rest in. Its released outbox event no longer
 * shows that it is running, and the wrong state is written last.
 */
async function finalState(
  busy: string,
  read: () => Promise<string>
): Promise<string> {
  await world.settle()
  for (let waited = 0; (await read()) === busy; waited += 50) {
    if (waited > 5_000) throw new Error(`Still ${busy} after 5 seconds`)
    await sleep(50)
  }
  await sleep(500)
  return read()
}

/** What happens when the outbox takes work back while a provider answers. */
async function releaseClaim(eventType: string): Promise<void> {
  await world.db.query(
    `UPDATE outbox_event
     SET state = 'PENDING', claim_token = NULL, claimed_at = NULL,
         lease_until = NULL, available_at = now() + interval '1 hour'
     WHERE event_type = $1 AND state::text IN ('CLAIMED', 'QUEUED')`,
    [eventType]
  )
}

testKnownProblem(
  world,
  7,
  "a refund Paystack accepted is not marked as failed",
  async () => {
    await world.renewSessions()
    const refundId = await excessPayment()
    paystack.once("POST /refund", () =>
      releaseClaim("REFUND_SUBMISSION_REQUIRED")
    )
    await approve(refundId)
    const state = await finalState("SUBMITTING", () =>
      world.db.value("SELECT state FROM refund WHERE id = $1", [refundId])
    )
    assert.notEqual(state, "FAILED")
  }
)

testKnownProblem(
  world,
  7,
  "a message Hubtel accepted is not marked as uncertain",
  async () => {
    await world.renewSessions()
    hubtel.once("POST /", () => releaseClaim("DELIVERY_MESSAGE_REQUESTED"))
    const { reference } = await world.sell(agent, productId)
    const state = await finalState("PENDING", () =>
      world.db.value(
        `SELECT m.state FROM delivery_message m
         JOIN "order" o ON o.id = m.order_id WHERE o.public_reference = $1`,
        [reference]
      )
    )
    assert.notEqual(state, "UNKNOWN")
  }
)

let exceptionId: string

test("a late payment without stock becomes an exception", async () => {
  await world.renewSessions()
  const late = await world.placeOrder(agent, productId)
  await world.advance(24 * 60)
  await world.running.runJob("payment-reconciliation")
  // Everything left is sold or set aside before the buyer finally pays.
  await world.db.query(
    `UPDATE voucher SET availability = 'QUARANTINED'
     WHERE availability = 'AVAILABLE'`
  )
  accepted(await world.pay(late.paymentReference))
  world.check("status of an exception", await world.api.get(late.path))
  exceptionId = await world.db.value(
    `SELECT id FROM "order" WHERE public_reference = $1`,
    [late.reference]
  )
  await world.renewSessions()
  const { token } = administrator
  const base = "/v1/admin/orders/fulfillment-exceptions"
  world.check(
    "refund an order that is not an exception",
    await world.api.post(
      `${base}/${NO_ID}/refund-request`,
      { reason: "No stock" },
      { token }
    )
  )
  world.check(
    "refund an exception without a reason",
    await world.api.post(`${base}/${exceptionId}/refund-request`, {}, { token })
  )
})

testKnownProblem(world, 9, "exceptions can be listed", async () => {
  const response = await world.api.get(
    "/v1/admin/orders/fulfillment-exceptions",
    { token: administrator.token }
  )
  assert.equal(response.status, 200)
  assert.equal(response.body[0].id, exceptionId)
})

testKnownProblem(world, 9, "an exception can be refunded", async () => {
  const path = `/v1/admin/orders/fulfillment-exceptions/${exceptionId}/refund-request`
  const request = () =>
    world.api.post(
      path,
      { reason: "No stock left" },
      { token: administrator.token }
    )
  const [first, second] = [await request(), await request()]
  assert.equal(
    await world.db.value(
      "SELECT count(*)::int FROM refund WHERE order_id = $1",
      [exceptionId]
    ),
    1,
    "one refund is created"
  )
  assert.equal(first.status, 201)
  assert.equal(second.status, 409, "a second request is refused")
})

testKnownProblem(world, 9, "refunds can be listed and approved", async () => {
  const { token } = administrator
  const list = await world.api.get("/v1/admin/refunds", { token })
  assert.equal(list.status, 200)
  const waiting = list.body.find(
    ({ orderId }: { orderId: string }) => orderId === exceptionId
  )
  const approved = await world.api.post(
    `/v1/admin/refunds/${waiting.id}/approve`,
    { reason: "No stock left" },
    { token }
  )
  assert.equal(approved.status, 201)
})

testKnownProblem(world, 5, "every event is handled in the end", async () => {
  await world.running.runJob("outbox-repair")
  await world.settle()
  assert.deepEqual(
    await world.db.query(
      `SELECT DISTINCT event_type FROM outbox_event
       WHERE state = 'PENDING' AND available_at <= now() ORDER BY 1`
    ),
    []
  )
})

testFinish(world)
