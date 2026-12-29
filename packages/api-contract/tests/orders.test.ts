import assert from "node:assert/strict"
import { test } from "node:test"
import { LOOPS, PAYSTACK_SECRET_KEY } from "../src/keys.ts"
import { failed } from "../src/providers.ts"
import {
  agentPhoneFingerprint,
  orderContactFingerprint,
  readAgentPhone,
  readOrderContact,
  readVoucher,
  voucherFingerprint,
} from "../src/storage.ts"
import {
  accepted,
  idempotent,
  NO_ID,
  testFinish,
  useWorld,
  type Administrator,
  type Agent,
  type Order,
} from "../src/world.ts"

const world = useWorld("orders")
const { paystack, hubtel, loops } = world.providers

let administrator: Administrator
let agent: Agent
let productId: string
let order: Order

const access = (of: Order) => ({
  headers: { "x-checkout-token": of.checkoutToken },
})
const orderState = (reference: string) =>
  world.db.query(
    `SELECT o.payment_state, o.fulfillment_state, a.attempt_number, a.state,
            a.classification, a.provider_status, r.state AS reservation
     FROM "order" o
     JOIN payment_attempt a ON a.order_id = o.id
     JOIN inventory_reservation r ON r.payment_attempt_id = a.id
     WHERE o.public_reference = $1 ORDER BY a.attempt_number`,
    [reference]
  )

test("sets up a shop", async () => {
  administrator = await world.administrator()
  agent = await world.agent()
  productId = await world.stock(administrator, "WASSCE", 8)
  await world.price(agent, productId)
  world.check(
    "public channel",
    await world.api.get(`/v1/sales-channels/web/${agent.webSalesId}`)
  )
})

test("checks out", async () => {
  const body = {
    ...world.checkoutBody(productId, 2),
    deliveryEmail: "Buyer@Example.com",
    deliveryEmailConfirmation: "buyer@example.com",
  }
  world.secrets.add("buyer@example.com")
  const headers = idempotent()
  const response = world.check(
    "checkout",
    await world.checkout(agent, body, { headers })
  )
  order = world.order(agent, response)
  const [request] = paystack.sent("POST /transaction/initialize")
  world.checkValue("payment request", {
    path: request!.path,
    body: request!.body,
  })
  assert.equal(request!.headers.authorization, `Bearer ${PAYSTACK_SECRET_KEY}`)
  world.check(
    "checkout repeated with the same key",
    await world.checkout(agent, body, { headers })
  )
  assert.equal(paystack.sent("POST /transaction/initialize").length, 1)
  world.check(
    "another checkout with the same key",
    await world.checkout(agent, { ...body, quantity: 1 }, { headers })
  )
})

test("refuses bad checkouts", async () => {
  const body = world.checkoutBody(productId)
  const refusals: Array<[string, object]> = [
    ["no quantity", { ...body, quantity: 0 }],
    ["too many", { ...body, quantity: 6 }],
    ["different phones", { ...body, deliveryPhoneConfirmation: "0201234567" }],
    [
      "a foreign phone",
      {
        ...body,
        deliveryPhone: "+447700900123",
        deliveryPhoneConfirmation: "+447700900123",
      },
    ],
    [
      "different emails",
      {
        ...body,
        deliveryEmail: "a@example.com",
        deliveryEmailConfirmation: "b@example.com",
      },
    ],
    [
      "a bad email",
      {
        ...body,
        deliveryEmail: "nope",
        deliveryEmailConfirmation: "nope",
      },
    ],
    ["an unknown product", { ...body, productId: NO_ID }],
    ["a price", { ...body, priceMinor: 1 }],
  ]
  for (const [name, refused] of refusals) {
    world.check(`checkout with ${name}`, await world.checkout(agent, refused))
  }
  const path = `/v1/sales-channels/web/${agent.webSalesId}/orders`
  world.check("checkout without a key", await world.api.post(path, body))
  world.check(
    "checkout at an unknown shop",
    await world.checkout({ ...agent, webSalesId: "0".repeat(24) }, body)
  )
  world.check(
    "checkout for more than the stock",
    await world.checkout(await soldOutShop(), world.checkoutBody(novdec, 2))
  )
})

let novdec: string
async function soldOutShop(): Promise<Agent> {
  novdec = await world.stock(administrator, "NOVDEC_PRIVATE", 1)
  await world.price(agent, novdec)
  return agent
}

test("an order waiting for payment", async () => {
  world.check("status without access", await world.api.get(order.path))
  world.check(
    "status with access",
    await world.api.get(order.path, access(order))
  )
  world.check(
    "status of an unknown order",
    await world.api.get(order.path.replace(/.{24}$/, "0".repeat(24)))
  )
  world.check(
    "verify before payment",
    await world.api.post(`${order.path}/verify`, undefined, access(order))
  )
  world.check(
    "verify without access",
    await world.api.post(`${order.path}/verify`)
  )
  world.check(
    "reveal before payment",
    await world.api.post(`${order.path}/reveal`, undefined, access(order))
  )
  world.check(
    "reveal without access",
    await world.api.post(`${order.path}/reveal`)
  )
  world.check(
    "retry while a payment is open",
    await world.api.post(`${order.path}/retry`, undefined, {
      headers: { ...access(order).headers, ...idempotent() },
    })
  )
})

test("accepts only Paystack's word for a payment", async () => {
  const transaction = paystack.transaction(order.paymentReference)
  const success = { ...transaction, status: "success" }
  const { body, signature } = paystack.webhook("charge.success", success)
  const send = (rawBody: string, headers: Record<string, string>) =>
    world.api.call("POST", "/v1/payments/paystack/webhook", {
      rawBody,
      headers,
    })
  world.check("webhook without a signature", await send(body, {}))
  world.check(
    "webhook with a bad signature",
    await send(body, { "x-paystack-signature": signature.replace(/^./, "z") })
  )
  world.check(
    "webhook with a changed body",
    await send(body.replace(/success/g, "failed"), {
      "x-paystack-signature": signature,
    })
  )
  world.check("webhook that is not JSON", await send("{", {}))
  world.check(
    "webhook for another payment",
    await world.webhook("charge.success", {
      ...success,
      reference: "DASHCHECKER-unknown",
    })
  )
  assert.equal(
    accepted(await world.api.get(order.path)).body.paymentState,
    "UNPAID"
  )

  // The payment succeeds, for less than the price.
  transaction.status = "success"
  transaction.amount = 100
  world.check(
    "webhook for the wrong amount",
    await world.webhook("charge.success", transaction)
  )
  world.checkValue(
    "order after a wrong amount",
    await orderState(order.reference)
  )
})

test("delivers a paid order once", async () => {
  order = await world.placeOrder(agent, productId, 2)
  await Promise.all([
    world.pay(order.paymentReference),
    world.pay(order.paymentReference),
    world.pay(order.paymentReference),
  ])
  world.check("webhook repeated", await world.pay(order.paymentReference))
  await world.settle()
  world.check(
    "status when paid",
    await world.api.get(order.path, access(order))
  )
  world.checkValue("order when paid", await orderState(order.reference))
  world.checkValue(
    "ledger when paid",
    await world.db.query(
      `SELECT type, amount_minor, source_type FROM ledger_entry ORDER BY type`
    )
  )
  world.check(
    "reveal",
    await world.api.post(`${order.path}/reveal`, undefined, access(order))
  )
  const revealed = accepted(
    await world.api.post(`${order.path}/reveal`, undefined, access(order))
  ).body.vouchers as Array<{ serialNumber: string; pin: string }>
  for (const { serialNumber, pin } of revealed) {
    assert.equal(pin.slice(-6), serialNumber.slice(-6), "each PIN is its own")
  }
  const messages = hubtel
    .messagesTo("0241234567")
    .filter((content) => content.includes(order.reference))
  world.checkValue("voucher messages", messages.sort())
  world.check(
    "verify when paid",
    await world.api.post(`${order.path}/verify`, undefined, {
      headers: {
        ...access(order).headers,
        "x-payment-reference": order.paymentReference,
      },
    })
  )
  world.check(
    "retry when paid",
    await world.api.post(`${order.path}/retry`, undefined, {
      headers: { ...access(order).headers, ...idempotent() },
    })
  )
})

test("finds a payment when the webhook never arrives", async () => {
  const quiet = await world.placeOrder(agent, productId)
  paystack.transaction(quiet.paymentReference).status = "success"
  const found = await world.api.post(
    `${quiet.path}/verify`,
    undefined,
    access(quiet)
  )
  // The message may or may not have been sent by the time this answers.
  delete found.body.delivery
  world.check("verify finds the payment", found)

  const silent = await world.placeOrder(agent, productId)
  paystack.transaction(silent.paymentReference).status = "success"
  await world.advance(3)
  await world.running.runJob("payment-reconciliation")
  assert.equal(
    accepted(await world.api.get(silent.path)).body.paymentState,
    "PAID"
  )
})

test("retries a failed payment, up to three attempts", async () => {
  const retried = await world.placeOrder(agent, productId)
  const fail = async (reference: string) => {
    paystack.transaction(reference).status = "failed"
    accepted(
      await world.webhook("charge.failed", paystack.transaction(reference))
    )
  }
  await fail(retried.paymentReference)
  world.checkValue(
    "order after a failed payment",
    await orderState(retried.reference)
  )
  const path = `${retried.path}/retry`
  const headers = { ...access(retried).headers, ...idempotent() }
  world.check(
    "retry without access",
    await world.api.post(path, undefined, { headers: idempotent() })
  )
  world.check(
    "retry without a key",
    await world.api.post(path, undefined, access(retried))
  )
  const second = world.check(
    "retry",
    await world.api.post(path, undefined, { headers })
  ).body
  world.check(
    "retry repeated with the same key",
    await world.api.post(path, undefined, { headers })
  )
  await fail(second.payment.reference)
  const retry = () =>
    world.api.post(path, undefined, {
      headers: { ...access(retried).headers, ...idempotent() },
    })
  await fail(accepted(await retry()).body.payment.reference)
  world.check("retry a fourth time", await retry())
  world.checkValue(
    "order after three failed payments",
    await orderState(retried.reference)
  )
})

test("starting a payment can fail or be uncertain", async () => {
  const before = await availableStock()
  paystack.once("POST /transaction/initialize", failed(400, "Invalid amount"))
  world.check(
    "checkout rejected by Paystack",
    await world.checkout(agent, world.checkoutBody(productId)),
    503
  )
  assert.equal(await availableStock(), before, "the voucher is released")

  paystack.once("POST /transaction/initialize", "drop")
  const uncertain = world.check(
    "checkout when Paystack does not answer",
    await world.checkout(agent, world.checkoutBody(productId)),
    503
  )
  assert.equal(await availableStock(), before - 1, "it stays reserved")
  assert.ok(uncertain.status)
  const reference = await world.db.value<string>(
    `SELECT public_reference FROM "order" ORDER BY created_at DESC LIMIT 1`
  )
  world.checkValue("order when Paystack does not answer", [
    ...(await orderState(reference)),
  ])
  await world.advance(3)
  await world.running.runJob("payment-initialization")
  world.checkValue(
    "order after the payment is started again",
    await orderState(reference)
  )
  await world.advance(24 * 60)
  await world.running.runJob("payment-reconciliation")
  world.checkValue("order nobody paid", await orderState(reference))
})

function availableStock(): Promise<number> {
  return world.db.value(
    `SELECT count(*)::int FROM voucher
     WHERE product_id = $1 AND availability = 'AVAILABLE'`,
    [productId]
  )
}

test("recovers vouchers with the delivery phone", async () => {
  const request = "/v1/buyer-recovery/request"
  const verify = "/v1/buyer-recovery/verify"
  const vouchers = "/v1/buyer-recovery/vouchers"
  const sent = hubtel.requests.length
  world.check(
    "recovery for an unknown order",
    await world.api.post(request, { orderReference: `DRF-${"0".repeat(24)}` })
  )
  assert.equal(hubtel.requests.length, sent, "no SMS is sent")
  world.check("recovery without an order", await world.api.post(request, {}))
  const challenge = world.check(
    "recovery",
    await world.api.post(request, { orderReference: order.reference })
  ).body
  const code = hubtel.latestCode("0241234567")
  const attempt = { challengeId: challenge.challengeId, code }
  world.check(
    "recovery with a wrong code",
    await world.api.post(verify, {
      ...attempt,
      code: code === "111111" ? "222222" : "111111",
    })
  )
  const { recoveryToken } = world.check(
    "recovery verified",
    await world.api.post(verify, attempt)
  ).body
  world.check("recovery code used twice", await world.api.post(verify, attempt))
  world.check(
    "recovered vouchers",
    await world.api.get(vouchers, { token: recoveryToken })
  )
  world.check(
    "recovered vouchers without a token",
    await world.api.get(vouchers)
  )
  await world.advance(60)
  world.check(
    "recovered vouchers after the token expires",
    await world.api.get(vouchers, { token: recoveryToken })
  )
})

test("emails vouchers as well when the buyer gave an address", async () => {
  await world.renewSessions()
  await world.importVouchers(administrator, productId, 5)
  const emailed = world.order(
    agent,
    await world.checkout(agent, {
      ...world.checkoutBody(productId),
      deliveryEmail: "buyer@example.com",
      deliveryEmailConfirmation: "buyer@example.com",
    })
  )
  accepted(await world.pay(emailed.paymentReference))
  await world.settle()
  world.checkValue(
    "email request",
    loops.requests.map(({ headers, body }) => ({
      idempotencyKey: headers["idempotency-key"],
      body,
    }))
  )
  assert.equal(
    loops.requests[0]!.headers.authorization,
    `Bearer ${LOOPS.apiKey}`
  )
})

test("does not resend when a delivery may have gone out", async () => {
  hubtel.once("POST /", { status: 503, body: {} })
  const delayed = await world.sell(agent, productId)
  await world.settle()
  const messages = () =>
    world.db.query(
      `SELECT channel, m.state, attempt_count FROM delivery_message m
       JOIN "order" o ON o.id = m.order_id WHERE o.public_reference = $1`,
      [delayed.reference]
    )
  world.checkValue("delivery after a provider failure", await messages())
  await world.advance(30)
  await world.running.runJob("outbox-repair")
  await world.settle()
  world.checkValue("delivery later", await messages())
})

test("an order's price expires", async () => {
  const slow = await world.placeOrder(agent, productId)
  paystack.transaction(slow.paymentReference).status = "failed"
  accepted(
    await world.webhook(
      "charge.failed",
      paystack.transaction(slow.paymentReference)
    )
  )
  await world.advance(24 * 60)
  world.check(
    "retry after the price expires",
    await world.api.post(`${slow.path}/retry`, undefined, {
      headers: { ...access(slow).headers, ...idempotent() },
    })
  )
})

test("agents and staff see the orders", async () => {
  // Later than every order so far, so that the periods are predictable.
  await world.advance(40 * 24 * 60)
  await world.renewSessions()
  const auth = "/v1/agent-auth"
  const { token } = agent
  world.check("agent orders", await world.api.get(`${auth}/orders`, { token }))
  world.check(
    "agent orders, second page",
    await world.api.get(`${auth}/orders?page=2&limit=3`, { token })
  )
  world.check(
    "agent orders with a bad page",
    await world.api.get(`${auth}/orders?page=0&limit=1000`, { token })
  )
  world.check(
    "agent sales summary",
    await world.api.get(`${auth}/sales-summary`, { token })
  )
  const staff = { token: administrator.token }
  world.check("admin orders", await world.api.get("/v1/admin/orders", staff))
  world.check(
    "admin orders, second page",
    await world.api.get("/v1/admin/orders?page=2&limit=2", staff)
  )
  world.check(
    "admin orders without a session",
    await world.api.get("/v1/admin/orders")
  )
  world.check(
    "admin agent orders",
    await world.api.get(`/v1/admin/agents/${agent.id}/orders?limit=2`, staff)
  )
  world.check(
    "admin agent summary",
    await world.api.get(`/v1/admin/agents/${agent.id}/summary`, staff)
  )
  world.check(
    "inventory after sales",
    await world.api.get("/v1/admin/inventory", staff)
  )
})

test("stores vouchers and contacts in the shared encrypted format", async () => {
  const vouchers = await world.db.query<Parameters<typeof readVoucher>[0]>(
    `SELECT v.*, b.encrypted_data_key FROM voucher v
     JOIN inventory_batch b ON b.id = v.batch_id`
  )
  assert.ok(vouchers.length > 0)
  for (const row of vouchers) {
    const { serialNumber, pin } = readVoucher(row)
    assert.match(serialNumber, /^CONTRACT\d{6}$/)
    assert.equal(pin, `987654${serialNumber.slice(-6)}`)
    assert.deepEqual(
      [row.serial_fingerprint, row.pin_fingerprint],
      [
        voucherFingerprint("serial", serialNumber),
        voucherFingerprint("pin", pin),
      ]
    )
  }

  const phone = agent.phone.replace(/^0/, "233")
  const [stored] = await world.db.query<Record<string, Buffer>>(
    "SELECT phone_ciphertext, phone_fingerprint FROM agent WHERE id = $1",
    [agent.id]
  )
  assert.equal(readAgentPhone(stored!.phone_ciphertext!), phone)
  assert.deepEqual(stored!.phone_fingerprint, agentPhoneFingerprint(phone))

  const [contact] = await world.db.query<Record<string, Buffer>>(
    `SELECT * FROM "order" WHERE delivery_email_ciphertext IS NOT NULL LIMIT 1`
  )
  assert.equal(
    readOrderContact(contact!.delivery_phone_ciphertext!, "phone:delivery"),
    "233241234567"
  )
  assert.equal(
    readOrderContact(contact!.delivery_email_ciphertext!, "email:delivery"),
    "buyer@example.com"
  )
  assert.deepEqual(
    contact!.delivery_phone_fingerprint,
    orderContactFingerprint("phone:delivery", "233241234567")
  )
})

testFinish(world)
