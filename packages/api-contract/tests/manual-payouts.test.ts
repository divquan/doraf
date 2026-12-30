import assert from "node:assert/strict"
import { test } from "node:test"
import {
  accepted,
  NO_ID,
  testFinish,
  useWorld,
  type Administrator,
  type Agent,
} from "../src/world.ts"

/** Payouts that an administrator starts. Only the Go API has them. */
const world = useWorld("manual-payouts")

const payout = {
  netAmountMinor: "1000",
  destination: "Cash at the office",
  reason: "The agent has no Mobile Money",
}

let administrator: Administrator
let agent: Agent

function start(body: object, agentId = agent.id, token = administrator.token) {
  return world.api.post(`/v1/admin/agents/${agentId}/manual-payouts`, body, {
    token,
  })
}

async function withdrawable(): Promise<string> {
  const { body } = accepted(
    await world.api.get(`/v1/admin/agents/${agent.id}/wallet`, {
      token: administrator.token,
    })
  )
  return body.withdrawableMinor as string
}

test("needs a balance", async () => {
  administrator = await world.administrator()
  agent = await world.agent()
  assert.equal(await withdrawable(), "0")
  assert.equal((await start(payout)).status, 409)

  const productId = await world.stock(administrator, "WASSCE", 10)
  await world.price(agent, productId, 2000)
  await world.sell(agent, productId, 5)
  await world.sell(agent, productId, 5)
  await world.settle()
  assert.ok(Number(await withdrawable()) >= 2200)
})

test("refuses mistakes and everyone but administrators", async () => {
  const support = await world.support(administrator)
  const wallet = `/v1/admin/agents/${agent.id}/wallet`
  const statuses = {
    support: (await start(payout, agent.id, support.token)).status,
    agent: (await start(payout, agent.id, agent.token)).status,
    walletForSupport: (await world.api.get(wallet, { token: support.token }))
      .status,
    unknownAgent: (await start(payout, NO_ID)).status,
    tooLittle: (await start({ ...payout, netAmountMinor: "999" })).status,
    tooMuch: (await start({ ...payout, netAmountMinor: "4999999" })).status,
    noReason: (await start({ ...payout, reason: "  " })).status,
    noDestination: (await start({ ...payout, destination: undefined })).status,
  }
  assert.deepEqual(statuses, {
    support: 403,
    agent: 401,
    walletForSupport: 403,
    unknownAgent: 404,
    tooLittle: 400,
    tooMuch: 409,
    noReason: 400,
    noDestination: 400,
  })
})

test("holds the money until the payout is confirmed", async () => {
  const before = Number(await withdrawable())
  const { body: made } = accepted(await start(payout))
  assert.equal(made.state, "AWAITING_MANUAL_PAYMENT")
  assert.equal(Number(await withdrawable()), before - 1100)
  assert.equal((await start(payout)).status, 409, "one at a time")

  const { body: shown } = accepted(
    await world.api.get("/v1/agent-wallet/withdrawals", { token: agent.token })
  )
  assert.equal(shown[0].id, made.id)
  assert.equal(shown[0].destinationMask, payout.destination)
  assert.equal(shown[0].network, "OTHER")

  accepted(
    await world.api.post(
      `/v1/admin/withdrawals/${made.id}/mark-paid`,
      { reference: "Receipt 17", confirmedNetAmountMinor: "1000" },
      { token: administrator.token }
    )
  )
  assert.equal(Number(await withdrawable()), before - 1100)
  await world.settle()
  assert.equal(world.providers.paystack.sent("POST /transfer").length, 0)
})

test("returns the money when it is cancelled", async () => {
  const before = await withdrawable()
  const { body: made } = accepted(await start(payout))
  accepted(
    await world.api.post(
      `/v1/admin/withdrawals/${made.id}/cancel`,
      { reason: "Not needed after all" },
      { token: administrator.token }
    )
  )
  assert.equal(await withdrawable(), before)
  assert.deepEqual(
    await world.db.query(
      `SELECT action, reason FROM audit_event
       WHERE entity_type = 'WITHDRAWAL' ORDER BY created_at`
    ),
    [
      { action: "MANUAL_PAYOUT_STARTED", reason: payout.reason },
      { action: "WITHDRAWAL_MANUAL_PAID", reason: "Manual payout confirmed" },
      { action: "MANUAL_PAYOUT_STARTED", reason: payout.reason },
      { action: "WITHDRAWAL_CANCELLED", reason: "Not needed after all" },
    ]
  )
})

testFinish(world)
