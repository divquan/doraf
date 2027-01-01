import assert from "node:assert/strict"
import { test } from "node:test"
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

const world = useWorld("test-batches")
const { paystack } = world.providers

let administrator: Administrator
let support: Administrator
let tester: Agent
let other: Agent
let productId: string
let realBatch: string
let testBatch: string

const batches = "/v1/admin/inventory/batches"
const as = ({ token }: Administrator) => ({ token })

const restrict = (batchId: string, agents: Agent[]) =>
  world.api.post(
    `${batches}/${batchId}/test-agents`,
    { agentIds: agents.map(({ id }) => id), reason: "Trying the shop" },
    as(administrator)
  )
const remove = (batchId: string) =>
  world.api.post(
    `${batches}/${batchId}/removal`,
    { reason: "Done with these" },
    as(administrator)
  )

/** How many vouchers of a batch are in each state. */
async function states(batchId: string): Promise<Record<string, number>> {
  const rows = await world.db.query<{ state: string; count: number }>(
    `SELECT availability::text AS state, count(*)::int AS count
     FROM voucher WHERE batch_id = $1 GROUP BY 1 ORDER BY 1`,
    [batchId]
  )
  return Object.fromEntries(rows.map(({ state, count }) => [state, count]))
}

/** The batches an order's vouchers came from. */
async function soldFrom({ reference }: Order): Promise<string[]> {
  const rows = await world.db.query<{ id: string }>(
    `SELECT DISTINCT v.batch_id AS id FROM "order" o
     JOIN order_item i ON i.order_id = o.id
     JOIN voucher_allocation a ON a.order_item_id = i.id
     JOIN voucher v ON v.id = a.voucher_id
     WHERE o.public_reference = $1`,
    [reference]
  )
  return rows.map(({ id }) => id)
}

async function fail(paymentReference: string) {
  paystack.transaction(paymentReference).status = "failed"
  accepted(
    await world.webhook("charge.failed", paystack.transaction(paymentReference))
  )
}

const buy = (agent: Agent, quantity = 1) =>
  world.checkout(agent, world.checkoutBody(productId, quantity))

test("sets up two shops", async () => {
  administrator = await world.administrator()
  support = await world.support(administrator)
  tester = await world.agent("Testing Agent")
  other = await world.agent("Other Agent")
  productId = await world.stock(administrator, "WASSCE", 10)
  realBatch = await world.db.value("SELECT id FROM inventory_batch")
  for (const agent of [tester, other]) await world.price(agent, productId)
})

test("adds test vouchers for selected agents", async () => {
  const body = {
    productId,
    vendorName: "Made up",
    vendorReference: "TEST-1",
    // The oldest stock sells first, which must not matter here.
    acquisitionDate: "2020-01-01",
    unitAcquisitionCostMinor: "0",
    reason: "Trying the shop",
    entries: Array.from({ length: 6 }, (_, index) => ({
      serialNumber: `TEST${index}`,
      pin: `00000000000${index}`,
    })),
  }
  const path = "/v1/admin/inventory/imports"
  world.check(
    "add for nobody",
    await world.api.post(path, { ...body, testAgentIds: [] }, as(administrator))
  )
  world.check(
    "add for an unknown agent",
    await world.api.post(
      path,
      { ...body, testAgentIds: [tester.id, NO_ID] },
      as(administrator)
    )
  )
  assert.equal(
    await world.db.value("SELECT count(*) FROM inventory_batch"),
    "1"
  )
  const added = world.check(
    "add",
    await world.api.post(
      path,
      { ...body, testAgentIds: [tester.id] },
      as(administrator)
    )
  )
  testBatch = added.body.batchId
  world.check(
    "inventory",
    await world.api.get("/v1/admin/inventory", as(support))
  )
  const { body: view } = accepted(
    await world.api.get(`${batches}/${testBatch}`, as(support))
  )
  world.checkValue("test batch", { ...view, vouchers: view.vouchers.length })
})

test("sells test vouchers through the selected agents only", async () => {
  assert.deepEqual(await soldFrom(await world.sell(other, productId)), [
    realBatch,
  ])
  assert.deepEqual(await soldFrom(await world.sell(tester, productId, 2)), [
    testBatch,
  ])

  // A retry, and money that arrives after the vouchers were let go.
  const order = await world.placeOrder(tester, productId)
  await fail(order.paymentReference)
  const retried = accepted(
    await world.api.post(`${order.path}/retry`, undefined, {
      headers: {
        "x-checkout-token": order.checkoutToken,
        ...idempotent(),
      },
    })
  )
  await fail(retried.body.payment.reference)
  accepted(await world.pay(order.paymentReference))
  assert.deepEqual(await soldFrom(order), [testBatch])
  assert.deepEqual(await states(testBatch), { AVAILABLE: 3, SOLD: 3 })
})

test("never falls back to real vouchers", async () => {
  world.check("more than the test vouchers", await buy(tester, 4))
  const last = await world.placeOrder(tester, productId, 3)
  assert.equal((await buy(tester)).status, 409)
  await fail(last.paymentReference)
  assert.deepEqual(await states(testBatch), { AVAILABLE: 3, SOLD: 3 })
})

test("changes who sells a test batch", async () => {
  const path = `${batches}/${testBatch}/test-agents`
  const body = { agentIds: [other.id], reason: "Trying the shop" }
  world.check("select nobody", await restrict(testBatch, []))
  world.check(
    "select an unknown agent",
    await world.api.post(
      path,
      { ...body, agentIds: [other.id, NO_ID] },
      as(administrator)
    )
  )
  world.check("select without a session", await world.api.post(path, body))
  world.check(
    "select as support",
    await world.api.post(path, body, as(support))
  )
  world.check("select for an unknown batch", await restrict(NO_ID, [tester]))
  // Nothing has changed.
  assert.deepEqual(await soldFrom(await world.sell(tester, productId)), [
    testBatch,
  ])

  world.check("select another agent", await restrict(testBatch, [other]))
  assert.deepEqual(await soldFrom(await world.sell(tester, productId)), [
    realBatch,
  ])
  assert.deepEqual(await soldFrom(await world.sell(other, productId)), [
    testBatch,
  ])
  world.check("select both", await restrict(testBatch, [tester, other]))
})

test("marks real stock as a test batch", async () => {
  const batch = await world.importVouchers(administrator, productId, 2)
  const third = await world.agent("Third Agent")
  await world.price(third, productId)
  world.check("mark as test", await restrict(batch, [third]))
  assert.deepEqual(await soldFrom(await world.sell(third, productId)), [batch])
  assert.equal((await buy(third, 2)).status, 409)
  accepted(await remove(batch))
  assert.deepEqual(await soldFrom(await world.sell(third, productId)), [
    realBatch,
  ])
})

test("takes unsold vouchers off sale for good", async () => {
  await restrict(testBatch, [tester])
  const path = `${batches}/${testBatch}/removal`
  const body = { reason: "Done with these" }
  world.check(
    "remove without a reason",
    await world.api.post(path, {}, as(administrator))
  )
  world.check("remove without a session", await world.api.post(path, body))
  world.check(
    "remove as support",
    await world.api.post(path, body, as(support))
  )
  world.check("remove an unknown batch", await remove(NO_ID))

  // One voucher is left, and someone is paying for it.
  assert.deepEqual(await states(testBatch), { AVAILABLE: 1, SOLD: 5 })
  const order = await world.placeOrder(tester, productId)
  world.check("remove while a buyer pays", await remove(testBatch))
  assert.deepEqual(await states(testBatch), { RESERVED: 1, SOLD: 5 })
  await fail(order.paymentReference)
  assert.deepEqual(await states(testBatch), { SOLD: 5, VOID: 1 })
  world.check("remove again", await remove(testBatch))
  world.check("select after removal", await restrict(testBatch, [tester]))

  // The test is over.
  const paying = await world.placeOrder(tester, productId)
  world.check("remove real stock", await remove(realBatch))
  accepted(await world.pay(paying.paymentReference))
  assert.deepEqual(await soldFrom(paying), [realBatch])
  assert.equal((await buy(tester)).status, 409)
  world.check(
    "inventory afterwards",
    await world.api.get("/v1/admin/inventory", as(administrator))
  )
  const trail = await world.db.query<{
    safe_metadata: { testAgentIds?: string[] }
  }>(
    `SELECT action, actor_role, reason, safe_metadata FROM audit_event
     WHERE entity_type = 'INVENTORY_BATCH' ORDER BY created_at`
  )
  // Agents are listed by ID, and IDs are random: put the first agent first.
  for (const { safe_metadata } of trail) {
    safe_metadata.testAgentIds?.sort(
      (a, b) => Number(b === tester.id) - Number(a === tester.id)
    )
  }
  world.checkValue("audit trail", trail)
  world.checkValue(
    "removal events",
    await world.db.query(
      `SELECT event_type, previous_availability, resulting_availability,
         source_type, actor_id IS NOT NULL AS has_actor, count(*)::int AS count
       FROM inventory_event WHERE resulting_availability = 'VOID'
       GROUP BY 1, 2, 3, 4, 5 ORDER BY 1, 4`
    )
  )
})

test("sells test vouchers while the checker is not on sale", async () => {
  const sell = async (status: string) =>
    accepted(
      await world.api.post(
        `/v1/admin/products/${productId}/status`,
        { status, reason: "Trying the shop" },
        as(administrator)
      )
    )
  /** What the agent's store offers, and what the agent is told about it. */
  const seen = async ({ token, webSalesId }: Agent) => {
    const store = accepted(
      await world.api.get(`/v1/sales-channels/web/${webSalesId}`)
    )
    const prices = accepted(
      await world.api.get("/v1/agent-auth/prices", { token })
    )
    return {
      store: store.body.products.map(
        ({ status }: { status: string }) => status
      ),
      agent: prices.body.map(
        ({ product }: { product: { status: string } }) => product.status
      ),
    }
  }
  const open = { store: ["ACTIVE"], agent: ["ACTIVE"] }
  const closed = { store: [], agent: ["UNAVAILABLE"] }

  const real = await world.importVouchers(administrator, productId, 2)
  const testing = await world.importVouchers(administrator, productId, 2, [
    tester,
  ])
  await sell("UNAVAILABLE")
  assert.deepEqual(await seen(tester), open)
  assert.deepEqual(await seen(other), closed)
  assert.deepEqual(await soldFrom(await world.sell(tester, productId, 2)), [
    testing,
  ])
  // Sold out is not closed, and never real stock.
  assert.deepEqual(await seen(tester), open)
  world.check("the test vouchers ran out", await buy(tester))
  world.check("a store that is not testing", await buy(other))

  // The store closes with the test, and opens with the checker.
  accepted(await remove(testing))
  assert.deepEqual(await seen(tester), closed)
  assert.equal((await buy(tester)).status, 409)
  await sell("ACTIVE")
  assert.deepEqual(await seen(tester), open)
  assert.deepEqual(await soldFrom(await world.sell(tester, productId)), [real])
  accepted(await remove(real))
})

test("leaves nothing on sale when buyers come and go meanwhile", async () => {
  for (let round = 0; round < 5; round++) {
    const batch = await world.importVouchers(administrator, productId, 12)
    const held = await Promise.all(
      Array.from({ length: 6 }, () => world.placeOrder(other, productId))
    )
    const [removal, ...checkouts] = await Promise.all([
      remove(batch),
      ...Array.from({ length: 6 }, () => buy(other)),
      ...held.map(({ paymentReference }) => fail(paymentReference)),
    ])
    assert.equal(removal.status, 201)
    for (const response of checkouts) {
      if (!response) continue
      assert.ok([201, 409].includes(response.status), response.route)
      if (response.status === 201) {
        await fail(response.body.payment.reference)
      }
    }
    assert.deepEqual(await states(batch), { VOID: 12 })
  }
})

testFinish(world)
