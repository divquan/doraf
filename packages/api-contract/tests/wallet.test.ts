import assert from "node:assert/strict"
import { test } from "node:test"
import type { ApiResponse } from "../src/client.ts"
import { failed } from "../src/providers.ts"
import {
  accepted,
  NO_ID,
  testFinish,
  testKnownProblem,
  useWorld,
  type Administrator,
  type Agent,
} from "../src/world.ts"

const world = useWorld("wallet")
const { paystack } = world.providers
const wallet = "/v1/agent-wallet"
const admin = "/v1/admin/withdrawals"

let administrator: Administrator
let agent: Agent

test("a wallet before the first sale", async () => {
  administrator = await world.administrator()
  agent = await world.agent()
  const { token } = agent
  for (const name of [
    "summary",
    "transactions",
    "withdrawals",
    "payout-destination",
  ]) {
    world.check(
      `empty ${name}`,
      await world.api.get(`${wallet}/${name}`, { token })
    )
    world.check(
      `${name} without a token`,
      await world.api.get(`${wallet}/${name}`)
    )
  }
})

test("credits each sale once", async () => {
  const productId = await world.stock(administrator, "WASSCE", 20)
  await world.price(agent, productId, 2000)
  const orders = [
    await world.sell(agent, productId, 5),
    await world.sell(agent, productId, 5),
  ]
  for (const { paymentReference } of orders) {
    accepted(await world.pay(paymentReference))
  }
  await world.settle()
  world.check(
    "summary",
    await world.api.get(`${wallet}/summary`, { token: agent.token })
  )
  world.check(
    "transactions",
    await world.api.get(`${wallet}/transactions`, { token: agent.token })
  )
  world.check(
    "sales summary today",
    await world.api.get("/v1/agent-auth/sales-summary", { token: agent.token })
  )
})

test("sets a payout destination", async () => {
  const { token } = agent
  const destination = { network: "MTN", accountNumber: "0241234567" }
  world.secrets.add("241234567")
  const path = `${wallet}/payout-destination`
  world.check(
    "withdrawal without a destination",
    await withdraw("1000", await world.withdrawalToken(agent))
  )
  world.check(
    "validate a destination",
    await world.api.post(`${path}/validate`, destination, { token })
  )
  world.check(
    "validate an unknown account",
    await world.api.post(
      `${path}/validate`,
      { ...destination, accountNumber: "0240000000" },
      { token }
    ),
    502
  )
  world.check(
    "validate an unknown network",
    await world.api.post(
      `${path}/validate`,
      { ...destination, network: "GLO" },
      { token }
    ),
    502
  )
  world.check(
    "save a destination",
    await world.api.post(path, destination, { token })
  )
  world.check(
    "save a bad account number",
    await world.api.post(
      path,
      { ...destination, accountNumber: "12" },
      { token }
    ),
    502
  )
  world.check("destination", await world.api.get(path, { token }))
  world.checkValue("bank requests", [
    paystack.sent("GET /bank/resolve")[0]!.path,
    paystack.sent("POST /transferrecipient").at(-1)?.body ?? null,
  ])
})

function withdraw(
  netAmountMinor: string,
  withdrawalToken: string
): Promise<ApiResponse> {
  return world.api.post(
    `${wallet}/withdrawals`,
    { netAmountMinor, network: "MTN", withdrawalToken },
    { token: agent.token }
  )
}

/** Requests a withdrawal of GHS 10.00 and returns its ID. */
async function requested(): Promise<string> {
  const response = await withdraw("1000", await world.withdrawalToken(agent))
  return accepted(response).body.id as string
}

function act(id: string, action: string, body: object = {}) {
  return world.api.post(`${admin}/${id}/${action}`, body, {
    token: administrator.token,
  })
}

/** What an administrator sees of one withdrawal. */
async function seen(id: string): Promise<object> {
  const { body } = accepted(
    await world.api.get(admin, { token: administrator.token })
  )
  const items = (Array.isArray(body) ? body : body.items) as Array<{
    id: string
  }>
  return items.find((item) => item.id === id)!
}

async function balance(): Promise<unknown> {
  return accepted(
    await world.api.get(`${wallet}/summary`, { token: agent.token })
  ).body
}

testKnownProblem(
  world,
  11,
  "an agent with a long name can withdraw",
  async () => {
    const { token } = agent
    const save = async (accountName: string, accountNumber: string) => {
      paystack.accountName = accountName
      accepted(
        await world.api.post(
          `${wallet}/payout-destination`,
          { network: "MTN", accountNumber },
          { token }
        )
      )
    }
    await save("AKOSUA SERWAA BOATENG", "0247654321")
    const response = await withdraw("1000", await world.withdrawalToken(agent))
    await save("AMA MENSAH", "0241234567")
    assert.equal(response.status, 201)
    accepted(await act(response.body.id, "reject", { reason: "Only a test" }))
  }
)

test("refuses bad withdrawals", async () => {
  const token = await world.withdrawalToken(agent)
  world.check("withdrawal below the minimum", await withdraw("999", token))
  world.check("withdrawal above the maximum", await withdraw("5000001", token))
  world.check("withdrawal above the balance", await withdraw("900000", token))
  world.check("withdrawal of text", await withdraw("ten", token))
  world.check(
    "withdrawal with a wrong token",
    await withdraw("1000", "A".repeat(43))
  )
  world.check("withdrawal", await withdraw("1000", token))
  world.check("withdrawal with a used token", await withdraw("1000", token))
  world.check(
    "summary with a hold",
    await world.api.get(`${wallet}/summary`, { token: agent.token })
  )
})

test("rejects a withdrawal and releases its hold", async () => {
  const { body } = world.check(
    "admin withdrawals",
    await world.api.get(admin, { token: administrator.token })
  )
  const id = (Array.isArray(body) ? body : body.items)[0].id as string
  world.check("admin withdrawals without a session", await world.api.get(admin))
  world.check("reject without a reason", await act(id, "reject"))
  world.check("reject", await act(id, "reject", { reason: "Wrong account" }))
  world.check("reject twice", await act(id, "reject", { reason: "Again now" }))
  world.checkValue("wallet after a rejection", await balance())
})

test("pays through Paystack", async () => {
  const id = await requested()
  world.check("verify before a transfer", await act(id, "verify-transfer"))
  world.check("approve without a reason", await act(id, "approve"))
  world.check("approve", await act(id, "approve", { reason: "Looks right" }))
  world.check(
    "approve twice",
    await act(id, "approve", { reason: "Looks right" })
  )
  await world.settle()
  const [transfer] = paystack
    .sent("POST /transfer")
    .filter(({ path }) => path === "/transfer")
  world.checkValue("transfer request", transfer!.body)
  world.checkValue("withdrawal while pending", await seen(id))
  world.check("verify a pending transfer", await act(id, "verify-transfer"))

  const { reference } = transfer!.body as { reference: string }
  const settled = paystack.transfer(reference)
  settled.status = "success"
  world.check(
    "transfer webhook",
    await world.webhook("transfer.success", settled)
  )
  world.check(
    "transfer webhook repeated",
    await world.webhook("transfer.success", settled)
  )
  world.checkValue("withdrawal when paid", await seen(id))
  world.checkValue("wallet after a payout", await balance())

  settled.status = "reversed"
  accepted(await world.webhook("transfer.reversed", settled))
  world.checkValue("withdrawal when reversed", await seen(id))
  world.checkValue("wallet after a reversal", await balance())
  world.check(
    "transfer webhook with a bad signature",
    await world.api.call("POST", "/v1/payments/paystack/webhook", {
      rawBody: paystack.webhook("transfer.success", settled).body,
      headers: { "x-paystack-signature": "0".repeat(128) },
    })
  )
})

test("finishes a transfer that needs a merchant code", async () => {
  paystack.nextTransferStatus = "otp"
  const id = await requested()
  accepted(await act(id, "approve", { reason: "Looks right" }))
  await world.settle()
  paystack.nextTransferStatus = "pending"
  world.checkValue("withdrawal awaiting a merchant code", await seen(id))
  world.check(
    "finalize with a malformed code",
    await act(id, "finalize-transfer", { otp: "12" })
  )
  world.check(
    "finalize with a wrong code",
    await act(id, "finalize-transfer", { otp: "000000" }),
    502
  )
  world.check("finalize", await act(id, "finalize-transfer", { otp: "123456" }))
  world.check(
    "finalize twice",
    await act(id, "finalize-transfer", { otp: "123456" })
  )
  world.checkValue("withdrawal after the merchant code", await seen(id))
})

test("records a manual payout", async () => {
  const id = await requested()
  world.check(
    "approve for manual payout",
    await act(id, "approve", { reason: "Pay by hand", payoutMethod: "MANUAL" })
  )
  const payment = { reference: "MOMO-0001", confirmedNetAmountMinor: "1000" }
  world.check(
    "mark paid with another amount",
    await act(id, "mark-paid", { ...payment, confirmedNetAmountMinor: "999" })
  )
  world.check(
    "mark paid without a reference",
    await act(id, "mark-paid", { confirmedNetAmountMinor: "1000" })
  )
  world.check("mark paid", await act(id, "mark-paid", payment))
  world.check("mark paid twice", await act(id, "mark-paid", payment))

  const second = await requested()
  accepted(
    await act(second, "approve", {
      reason: "Pay by hand",
      payoutMethod: "MANUAL",
    })
  )
  world.check(
    "mark paid with a used reference",
    await act(second, "mark-paid", payment)
  )
  world.check("cancel", await act(second, "cancel", { reason: "Not sent" }))
  world.check("cancel twice", await act(second, "cancel"))
  world.check("cancel a paid withdrawal", await act(id, "cancel"))
  world.check("cancel nothing", await act(NO_ID, "cancel"))
  world.checkValue("wallet after manual payouts", await balance())
})

test("a refused transfer fails and releases its hold", async () => {
  paystack.once("POST /transfer", failed(400, "Your balance is not enough"))
  // The first match is the recipient when none is saved yet.
  const id = await requested()
  accepted(await act(id, "approve", { reason: "Looks right" }))
  await world.settle()
  world.checkValue("withdrawal when refused", await seen(id))
  world.checkValue("wallet after a refused transfer", await balance())
})

test("an uncertain transfer is looked up, never sent twice", async () => {
  // Paystack makes the transfer, but its answer is lost.
  paystack.once("POST /transfer", "drop")
  const id = await requested()
  accepted(await act(id, "approve", { reason: "Looks right" }))
  await world.settle()
  world.checkValue("withdrawal when uncertain", await seen(id))
  const reference = await world.db.value<string>(
    "SELECT provider_reference FROM transfer_attempt WHERE withdrawal_id = $1",
    [id]
  )
  paystack.transfers.set(reference, {
    reference,
    transfer_code: "TRF_lost",
    amount: 1000,
    currency: "GHS",
    status: "success",
  })
  await world.advance(10)
  await world.running.runJob("withdrawal-reconciliation")
  world.checkValue("withdrawal after looking it up", await seen(id))
  const sent = paystack
    .sent("POST /transfer")
    .filter(
      ({ body }) => (body as { reference?: string }).reference === reference
    )
  assert.equal(sent.length, 1)
})

test("cannot spend the same balance twice", async () => {
  await world.renewSessions()
  const available = await world.db.value<string>(
    "SELECT sum(amount_minor) FROM ledger_entry"
  )
  const most = String(BigInt(available) - 100n)
  const tokens = [
    await world.withdrawalToken(agent),
    await world.withdrawalToken(agent),
    await world.withdrawalToken(agent),
  ]
  const responses = await Promise.all(
    tokens.map((token) => withdraw(most, token))
  )
  assert.equal(responses.filter(({ status }) => status === 201).length, 1)
  assert.equal(
    await world.db.value(
      "SELECT count(*)::int FROM wallet_hold WHERE state = 'ACTIVE'"
    ),
    1
  )
  world.check(
    "agent withdrawals",
    await world.api.get(`${wallet}/withdrawals`, { token: agent.token })
  )
  const transactions = await world.api.get(`${wallet}/transactions`, {
    token: agent.token,
  })
  const items = transactions.body.items as Array<{
    createdAt: string
    type: string
  }>
  const times = items.map(({ createdAt }) => createdAt)
  assert.deepEqual(times, times.toSorted().reverse(), "newest first")
  // A payout and its fee are written together, so their order is not fixed.
  items.sort(
    (left, right) =>
      right.createdAt.localeCompare(left.createdAt) ||
      left.type.localeCompare(right.type)
  )
  world.check("all transactions", transactions)
  world.checkValue(
    "withdrawal audit trail",
    await world.db.query(
      `SELECT action, reason FROM audit_event
       WHERE entity_type = 'WITHDRAWAL' ORDER BY created_at`
    )
  )
})

testFinish(world)
