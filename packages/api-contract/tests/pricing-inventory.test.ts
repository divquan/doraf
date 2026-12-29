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
} from "../src/world.ts"

const world = useWorld("pricing-inventory")
const minutes = (count: number) =>
  new Date(Date.now() + count * 60_000).toISOString()

let administrator: Administrator
let support: Administrator
let agent: Agent
let productId: string

test("sets up staff and an agent", async () => {
  administrator = await world.administrator()
  support = await world.support(administrator)
  agent = await world.agent()
  productId = await world.productId("WASSCE")
})

test("imports vouchers", async () => {
  const { token } = administrator
  const preview = "/v1/admin/inventory/imports/preview"
  const entries = [
    { serialNumber: "ABC0000001", pin: "012345678901" },
    { serialNumber: "abc0000002", pin: "112345678901" },
  ]
  entries.forEach(({ pin }) => world.secrets.add(pin))
  world.check(
    "preview",
    await world.api.post(preview, { productId, entries }, { token })
  )
  world.check(
    "preview with bad rows",
    await world.api.post(
      preview,
      {
        productId,
        entries: [
          entries[0],
          { serialNumber: "abc0000001", pin: "999999999999" },
          { serialNumber: "ABC0000003", pin: entries[0]!.pin },
          { serialNumber: "", pin: "12" },
        ],
      },
      { token }
    )
  )
  world.check(
    "preview with no rows",
    await world.api.post(preview, { productId, entries: [] }, { token })
  )
  world.check("preview without a session", await world.api.post(preview, {}))

  const path = "/v1/admin/inventory/imports"
  const batch = {
    productId,
    vendorName: "First Vendor",
    vendorReference: "INV-1",
    acquisitionDate: "2026-02-28",
    unitAcquisitionCostMinor: "850",
    reason: "February stock",
    entries,
  }
  const { batchId } = world.check(
    "import",
    await world.api.post(path, batch, { token })
  ).body
  world.check(
    "import the same vouchers again",
    await world.api.post(
      path,
      { ...batch, vendorReference: "INV-2" },
      { token }
    )
  )
  world.check(
    "import for an unknown product",
    await world.api.post(path, { ...batch, productId: NO_ID }, { token })
  )
  world.check(
    "import with a bad date and cost",
    await world.api.post(
      path,
      {
        ...batch,
        acquisitionDate: "28/02/2026",
        unitAcquisitionCostMinor: 1.5,
      },
      { token }
    )
  )
  world.check(
    "import as support",
    await world.api.post(path, batch, { token: support.token })
  )

  world.check(
    "inventory",
    await world.api.get("/v1/admin/inventory", { token })
  )
  world.check(
    "inventory without a session",
    await world.api.get("/v1/admin/inventory")
  )
  const batchPath = `/v1/admin/inventory/batches/${batchId}`
  const batchView = await world.api.get(batchPath, { token })
  // Vouchers imported together have no fixed order.
  batchView.body.vouchers.sort(
    (left: { serialMask: string }, right: { serialMask: string }) =>
      left.serialMask.localeCompare(right.serialMask)
  )
  world.check("batch", batchView)
  world.check(
    "batch that does not exist",
    await world.api.get(`/v1/admin/inventory/batches/${NO_ID}`, { token })
  )
  world.checkValue(
    "inventory events",
    await world.db.query(
      `SELECT event_type, count(*)::int AS count FROM inventory_event
       GROUP BY 1 ORDER BY 1`
    )
  )
})

test("default prices", async () => {
  const { token } = administrator
  const path = `/v1/admin/products/${productId}/pricing-policies`
  const policy = {
    basePriceMinor: 1000,
    maximumRetailPriceMinor: 2000,
    effectiveFrom: minutes(-1),
    reason: "Launch price",
  }
  world.check(
    "pricing before any policy",
    await world.api.get("/v1/admin/products/pricing", { token })
  )
  const key = idempotent()
  const first = world.check(
    "set a default price",
    await world.api.post(path, policy, { token, headers: key })
  ).body
  assert.deepEqual(
    (await world.api.post(path, policy, { token, headers: key })).body,
    { ...first, replayed: true },
    "the same key returns the same result"
  )
  world.check(
    "the same key for another price",
    await world.api.post(
      path,
      { ...policy, basePriceMinor: 1100 },
      { token, headers: key }
    )
  )
  const refusals: Array<[string, object, Record<string, string>]> = [
    ["no idempotency key", policy, {}],
    ["a short idempotency key", policy, idempotent("short")],
    [
      "a maximum below base",
      { ...policy, maximumRetailPriceMinor: 900 },
      idempotent(),
    ],
    ["a negative price", { ...policy, basePriceMinor: -1 }, idempotent()],
    ["a fraction", { ...policy, basePriceMinor: 10.5 }, idempotent()],
    ["no reason", { ...policy, reason: undefined }, idempotent()],
  ]
  for (const [name, body, headers] of refusals) {
    world.check(
      `default price with ${name}`,
      await world.api.post(path, body, { token, headers })
    )
  }
  world.check(
    "default price for an unknown product",
    await world.api.post(
      `/v1/admin/products/${NO_ID}/pricing-policies`,
      policy,
      { token, headers: idempotent() }
    )
  )
  world.check(
    "default price as support",
    await world.api.post(path, policy, {
      token: support.token,
      headers: idempotent(),
    })
  )
  world.check(
    "pricing",
    await world.api.get("/v1/admin/products/pricing", { token })
  )
  world.check(
    "pricing without a session",
    await world.api.get("/v1/admin/products/pricing")
  )
})

test("product status", async () => {
  const { token } = administrator
  const path = `/v1/admin/products/${productId}/status`
  world.check(
    "activate",
    await world.api.post(path, { status: "ACTIVE", reason: "Ready" }, { token })
  )
  world.check(
    "status with a bad value",
    await world.api.post(
      path,
      { status: "GONE", reason: "Bad value" },
      { token }
    )
  )
  world.check(
    "status of an unknown product",
    await world.api.post(
      `/v1/admin/products/${NO_ID}/status`,
      { status: "ACTIVE", reason: "Ready" },
      { token }
    )
  )
  const bece = await world.productId("BECE")
  world.check(
    "activate a product without a price",
    await world.api.post(
      `/v1/admin/products/${bece}/status`,
      { status: "ACTIVE", reason: "Too early" },
      { token }
    )
  )
})

test("agent prices", async () => {
  const { token } = agent
  const path = `/v1/agent-auth/prices/${productId}`
  const headers = idempotent()
  const first = world.check(
    "set a retail price",
    await world.api.post(path, { retailPriceMinor: 1500 }, { token, headers })
  ).body
  assert.deepEqual(
    (await world.api.post(path, { retailPriceMinor: 1500 }, { token, headers }))
      .body,
    { ...first, replayed: true }
  )
  for (const [name, retailPriceMinor] of [
    ["below base", 999],
    ["above the maximum", 2001],
    ["that is text", "1500"],
  ] as const) {
    world.check(
      `retail price ${name}`,
      await world.api.post(
        path,
        { retailPriceMinor },
        { token, headers: idempotent() }
      )
    )
  }
  world.check(
    "retail price without a key",
    await world.api.post(path, { retailPriceMinor: 1500 }, { token })
  )
  world.check(
    "retail price of an unknown product",
    await world.api.post(
      `/v1/agent-auth/prices/${NO_ID}`,
      { retailPriceMinor: 1500 },
      { token, headers: idempotent() }
    )
  )
  world.check(
    "agent prices",
    await world.api.get("/v1/agent-auth/prices", { token })
  )
  world.check(
    "public channel with a price",
    await world.api.get(`/v1/sales-channels/web/${agent.webSalesId}`)
  )
})

test("overrides for one agent", async () => {
  const { token } = administrator
  const path = `/v1/admin/products/${productId}/agent-overrides/${agent.id}`
  const override = {
    basePriceMinor: 900,
    maximumRetailPriceMinor: 1400,
    effectiveFrom: minutes(-1),
    reason: "Volume seller",
  }
  const created = world.check(
    "override a price",
    await world.api.post(path, override, { token, headers: idempotent() })
  ).body
  world.check(
    "override for nobody",
    await world.api.post(
      `/v1/admin/products/${productId}/agent-overrides/${NO_ID}`,
      override,
      { token, headers: idempotent() }
    )
  )
  world.check(
    "override with nothing to change",
    await world.api.post(
      path,
      { effectiveFrom: minutes(-1), reason: "Empty" },
      { token, headers: idempotent() }
    )
  )
  world.check(
    "agent prices are clamped to the override",
    await world.api.get("/v1/agent-auth/prices", { token: agent.token })
  )
  const list = `/v1/admin/agents/${agent.id}/pricing-overrides`
  world.check("overrides", await world.api.get(list, { token }))
  world.check("overrides without a session", await world.api.get(list))

  const overrideId =
    created.id ??
    (await world.db.value<string>("SELECT id FROM agent_pricing_override"))
  const close = `${list}/${overrideId}/close`
  world.check(
    "close an override without a reason",
    await world.api.post(close, {}, { token })
  )
  world.check(
    "close an override",
    await world.api.post(close, { reason: "Ended" }, { token })
  )
  world.check(
    "close an override twice",
    await world.api.post(close, { reason: "Ended" }, { token })
  )
  world.check(
    "agent prices after the override",
    await world.api.get("/v1/agent-auth/prices", { token: agent.token })
  )
})

test("a scheduled price starts on time and clamps agents", async () => {
  const { token } = administrator
  const path = `/v1/admin/products/${productId}/pricing-policies`
  world.check(
    "schedule a price",
    await world.api.post(
      path,
      {
        basePriceMinor: 1600,
        maximumRetailPriceMinor: 2500,
        effectiveFrom: minutes(60),
        reason: "Vendor increase",
      },
      { token, headers: idempotent() }
    )
  )
  world.check(
    "pricing with a scheduled change",
    await world.api.get("/v1/admin/products/pricing", { token })
  )
  await world.settle()
  assert.equal(
    await world.db.value(
      `SELECT count(*)::int FROM outbox_event
       WHERE event_type = 'PRODUCT_PRICING_POLICY_ACTIVATION_DUE'
         AND state = 'PENDING'`
    ),
    1,
    "nothing happens before the start time"
  )

  await world.advance(61)
  await world.running.runJob("outbox-repair")
  await world.settle()
  world.check(
    "agent prices after a scheduled increase",
    await world.api.get("/v1/agent-auth/prices", { token: agent.token })
  )
  accepted(await world.api.get(`/v1/sales-channels/web/${agent.webSalesId}`))
})

testFinish(world)
