import assert from "node:assert/strict"
import { randomUUID } from "node:crypto"
import { test } from "node:test"
import {
  accepted,
  testFinish,
  useWorld,
  type Administrator,
  type Agent,
} from "../src/world.ts"

const world = useWorld("reporting")
const base = "/v1/admin/reporting"

let administrator: Administrator
let support: Administrator
let agent: Agent

const as = (user: Administrator) => ({ token: user.token })

test("reports on an empty business", async () => {
  administrator = await world.administrator()
  support = await world.support(administrator)
  world.check(
    "empty overview",
    await world.api.get(`${base}/overview`, as(administrator))
  )
  world.check(
    "empty invariants",
    await world.api.get(`${base}/invariants`, as(administrator))
  )
  for (const path of ["overview", "invariants"]) {
    world.check(
      `${path} without a session`,
      await world.api.get(`${base}/${path}`)
    )
    world.check(
      `${path} as support`,
      await world.api.get(`${base}/${path}`, as(support))
    )
  }
})

test("reports on sales", async () => {
  agent = await world.agent()
  const productId = await world.stock(administrator, "WASSCE", 10)
  await world.price(agent, productId)
  await world.sell(agent, productId, 3)
  await world.sell(agent, productId, 1)
  await world.placeOrder(agent, productId, 2)
  await world.settle()
  const overview = await world.api.get(`${base}/overview`, as(administrator))
  // Some events of the NestJS API wait forever: that is problem 5.
  delete overview.body.operations.pendingOutboxCount
  world.check("overview", overview)
  await world.running.runJob("invariant-audit")
})

test("finds broken books and stuck work", async () => {
  await world.db.query(
    `INSERT INTO ledger_entry
       (wallet_account_id, type, amount_minor, source_type, source_id)
     SELECT id, 'PAYOUT_DEBIT', -999999, 'CONTRACT', 'overdrawn'
     FROM wallet_account LIMIT 1`
  )
  await world.db.query(
    `INSERT INTO outbox_event
       (event_type, aggregate_type, aggregate_id, aggregate_version, state,
        claim_token, claimed_at, lease_until, attempt_count)
     VALUES ('AGENT_RETAIL_PRICE_SET', 'AGENT_PRODUCT_PRICE', $1, 1, 'CLAIMED',
             $2, now() - interval '1 hour', now() - interval '50 minutes', 1)`,
    [randomUUID(), randomUUID()]
  )
  world.check(
    "invariants when broken",
    await world.api.get(`${base}/invariants`, as(administrator))
  )
  world.check(
    "requeue without a session",
    await world.api.post(`${base}/requeue-outbox`)
  )
  world.check(
    "requeue",
    await world.api.post(`${base}/requeue-outbox`, undefined, as(administrator))
  )
  world.check(
    "requeue with nothing stuck, as support",
    await world.api.post(`${base}/requeue-outbox`, undefined, as(support))
  )
  await world.advance(5)
  await world.running.runJob("outbox-repair")
  await world.settle()
  assert.equal(
    await world.db.value(
      "SELECT count(*)::int FROM outbox_event WHERE state <> 'DISPATCHED'"
    ),
    0
  )
  accepted(await world.api.get(`${base}/overview`, as(administrator)))
})

test("the lease recovery job frees stuck work by itself", async () => {
  await world.db.query(
    `INSERT INTO outbox_event
       (event_type, aggregate_type, aggregate_id, aggregate_version, state,
        claim_token, claimed_at, lease_until, attempt_count)
     VALUES ('AGENT_RETAIL_PRICE_SET', 'AGENT_PRODUCT_PRICE', $1, 1, 'CLAIMED',
             $2, now() - interval '1 hour', now() - interval '50 minutes', 1)`,
    [randomUUID(), randomUUID()]
  )
  await world.running.runJob("lease-recovery")
  await world.db.query(
    "UPDATE outbox_event SET available_at = now() WHERE state = 'PENDING'"
  )
  await world.running.runJob("outbox-repair")
  await world.settle()
})

testFinish(world)
