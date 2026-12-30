import assert from "node:assert/strict"
import { createHash } from "node:crypto"
import { readFileSync } from "node:fs"
import { after, test } from "node:test"
import { ApiClient, type ApiResponse } from "../src/client.ts"
import type { RunningApi } from "../src/target.ts"
import { go } from "../src/targets/go.ts"
import {
  accepted,
  idempotent,
  testFinish,
  useWorld,
  type Administrator,
  type Agent,
  type Order,
} from "../src/world.ts"

/*
 * Runs both APIs on one database that the NestJS API created, as the switch
 * between them will. Each must read what the other wrote. Delete this file with
 * the NestJS API.
 */

const world = useWorld("interop")
const migrations = new URL("../../../apps/api-go/migrations/", import.meta.url)

let other: RunningApi | undefined
let goApi: ApiClient
let administrator: Administrator
let agent: Agent
let productId: string
let order: Order
const batches: string[] = []

after(() => other?.stop())

test("starts both", async () => {
  assert.equal(world.target.name, "nest", "this file starts the Go API itself")
  // As the switch does it: the first migration is what the NestJS API already
  // made, and the others really run.
  await world.db.query(
    `CREATE TABLE schema_migration (name text PRIMARY KEY,
         checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`
  )
  const baseline = "0001_baseline.sql"
  await world.db.query(
    "INSERT INTO schema_migration (name, checksum) VALUES ($1, $2)",
    [
      baseline,
      createHash("sha256")
        .update(readFileSync(new URL(baseline, migrations)))
        .digest("hex"),
    ]
  )
  await go.prepareDatabase(world.db.url)
  other = await go.start({
    databaseUrl: world.db.url,
    providers: world.providerRoutes,
    logFile: world.logFile,
  })
  goApi = new ApiClient(other.url, (ip) => go.directCallerHeaders(ip))
})

test("Go accepts sessions that NestJS started", async () => {
  administrator = await world.administrator()
  productId = await world.stock(administrator, "BECE", 2)
  agent = await world.agent()
  const { token } = administrator
  accepted(await goApi.get("/v1/admin/inventory", { token }))
  accepted(await goApi.get("/v1/agent-auth/session", { token: agent.token }))
  await world.price(agent, productId)
})

test("each finds the vouchers the other imported", async () => {
  const { token } = administrator
  const imports = "/v1/admin/inventory/imports"
  const entries = [1, 2, 3].map((number) => ({
    serialNumber: `CONTRACT90000${number}`,
    pin: `98765490000${number}`,
  }))
  entries.forEach(({ pin }) => world.secrets.add(pin))
  const { body } = accepted(
    await goApi.post(
      imports,
      {
        productId,
        vendorName: "Go Vendor",
        vendorReference: "GO-1",
        acquisitionDate: "2026-01-16",
        unitAcquisitionCostMinor: "800",
        reason: "Imported by the Go API",
        entries,
      },
      { token }
    )
  )
  batches.push(
    body.batchId,
    await world.db.value(
      "SELECT id FROM inventory_batch WHERE vendor_name = 'Contract Vendor'"
    )
  )

  const fromNest = [{ serialNumber: "contract000001", pin: "987654000001" }]
  for (const [api, known] of [
    [world.api, entries],
    [goApi, fromNest],
  ] as const) {
    const preview = accepted(
      await api.post(
        `${imports}/preview`,
        { productId, entries: known },
        { token }
      )
    )
    assert.deepEqual(
      new Set(preview.body.errors.map((error: { code: string }) => error.code)),
      new Set(["SERIAL_ALREADY_EXISTS", "PIN_ALREADY_EXISTS"])
    )
    assert.equal(preview.body.acceptedRowCount, 0)
  }
})

test("NestJS decrypts vouchers that Go encrypted", async () => {
  order = await world.sell(agent, productId, 5)
  const { body } = accepted(
    await world.api.post(`${order.path}/reveal`, undefined, {
      headers: { "x-checkout-token": order.checkoutToken },
    })
  )
  assert.deepEqual(
    body.vouchers
      .map(({ serialNumber, pin }: Record<string, string>) => [
        serialNumber,
        pin,
      ])
      .sort(),
    [
      ["CONTRACT000001", "987654000001"],
      ["CONTRACT000002", "987654000002"],
      ["CONTRACT900001", "987654900001"],
      ["CONTRACT900002", "987654900002"],
      ["CONTRACT900003", "987654900003"],
    ]
  )
})

const buyer = (of: Order) => ({
  headers: { "x-checkout-token": of.checkoutToken },
})

test("each finishes an order that the other started", async () => {
  await world.importVouchers(administrator, productId, 4)
  const placed: Order[] = []
  for (const [seller, cashier] of [
    [goApi, world.api],
    [world.api, goApi],
  ] as const) {
    const started = world.order(
      agent,
      await seller.post(
        `/v1/sales-channels/web/${agent.webSalesId}/orders`,
        world.checkoutBody(productId, 2),
        { headers: idempotent() }
      )
    )
    const payment = world.providers.paystack.transaction(
      started.paymentReference
    )
    payment.status = "success"
    const { body, signature } = world.providers.paystack.webhook(
      "charge.success",
      payment
    )
    accepted(
      await cashier.call("POST", "/v1/payments/paystack/webhook", {
        rawBody: body,
        headers: { "x-paystack-signature": signature },
      })
    )
    placed.push(started)
  }
  await world.settle()
  for (const sold of [...placed, order]) {
    const [nest, go] = await Promise.all(
      [world.api, goApi].map((api) =>
        api.post(`${sold.path}/reveal`, undefined, buyer(sold))
      )
    )
    accepted(nest!)
    assert.deepEqual(go!.body, nest!.body)
    const messages = world.providers.hubtel
      .messagesTo("0241234567")
      .filter((content) => content.includes(sold.reference))
    assert.equal(messages.length, nest!.body.vouchers.length)
  }
})

test("Go pays a withdrawal that was requested from NestJS", async () => {
  const wallet = "/v1/agent-wallet"
  const { token } = agent
  accepted(
    await world.api.post(
      `${wallet}/payout-destination`,
      { network: "MTN", accountNumber: "0241234567" },
      { token }
    )
  )
  const { body } = accepted(
    await world.api.post(
      `${wallet}/withdrawals`,
      {
        netAmountMinor: "1000",
        network: "MTN",
        withdrawalToken: await world.withdrawalToken(agent),
      },
      { token }
    )
  )
  const recipient = await world.db.value(
    "SELECT recipient_code FROM transfer_recipient"
  )
  accepted(
    await goApi.post(
      `/v1/admin/withdrawals/${body.id}/approve`,
      { reason: "Looks right" },
      { token: administrator.token }
    )
  )
  await world.settle()
  const { paystack } = world.providers
  const [transfer, second] = paystack
    .sent("POST /transfer")
    .filter(({ path }) => path === "/transfer")
  assert.equal(second, undefined)
  const sent = transfer!.body as { reference: string; recipient: string }
  assert.equal(sent.recipient, recipient)
  const paid = paystack.transfer(sent.reference)
  paid.status = "success"
  accepted(await world.webhook("transfer.success", paid))
  const summary = accepted(await goApi.get(`${wallet}/summary`, { token })).body
  assert.equal(summary.activeHoldsMinor, "0")
})

test("both answer alike", async () => {
  await world.settle()
  const staff = administrator.token
  const admin = `/v1/admin/agents/${agent.id}`
  const auth = "/v1/agent-auth"
  const reads: Array<[string, string?]> = [
    ["/v1/catalog/products"],
    ["/v1/admin/inventory", staff],
    ...batches.map((id): [string, string] => [
      `/v1/admin/inventory/batches/${id}`,
      staff,
    ]),
    ["/v1/admin/products/pricing", staff],
    ["/v1/admin/orders", staff],
    [`${admin}/orders`, staff],
    [`${admin}/summary`, staff],
    [`${admin}/pricing-overrides`, staff],
    ["/v1/internal-auth/session", staff],
    [`${auth}/session`, agent.token],
    [`${auth}/onboarding`, agent.token],
    [`${auth}/sales-channel`, agent.token],
    [`${auth}/prices`, agent.token],
    [`${auth}/orders`, agent.token],
    [`${auth}/sales-summary`, agent.token],
    ["/v1/agent-wallet/summary", agent.token],
    ["/v1/agent-wallet/transactions", agent.token],
    ["/v1/agent-wallet/withdrawals", agent.token],
    ["/v1/agent-wallet/payout-destination", agent.token],
    ["/v1/admin/withdrawals", staff],
    [`/v1/sales-channels/web/${agent.webSalesId}`],
  ]
  const [nestStatus, goStatus] = await Promise.all([
    world.api.get(order.path, buyer(order)),
    goApi.get(order.path, buyer(order)),
  ])
  assert.deepEqual(goStatus.body, nestStatus.body)
  // NestJS lists a payout and its fee, written together, in any order.
  const answer = ({ status, body }: ApiResponse) => ({
    status,
    body: body.pagination
      ? {
          ...body,
          items: body.items.toSorted((a: { id: string }, b: { id: string }) =>
            a.id.localeCompare(b.id)
          ),
        }
      : body,
  })
  for (const [path, token] of reads) {
    const [nest, go] = await Promise.all([
      world.api.get(path, { token }),
      goApi.get(path, { token }),
    ])
    assert.equal(nest.status, 200, path)
    assert.deepEqual(answer(go), answer(nest), path)
  }
})

testFinish(world)
