import assert from "node:assert/strict"
import { test } from "node:test"
import {
  idempotent,
  NO_ID,
  testFinish,
  testKnownProblem,
  useWorld,
  type Administrator,
  type Agent,
} from "../src/world.ts"

const world = useWorld("pricing")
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
  world.check(
    "a malformed product ID",
    await world.api.post(
      `/v1/admin/products/${NO_ID}x/status`,
      { status: "ACTIVE", reason: "Bad address" },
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

test("schedules a price for later", async () => {
  const { token } = administrator
  const schedule = (start: string) =>
    world.api.post(
      `/v1/admin/products/${productId}/pricing-policies`,
      {
        basePriceMinor: 1600,
        maximumRetailPriceMinor: 2500,
        effectiveFrom: start,
        reason: "Vendor increase",
      },
      { token, headers: idempotent() }
    )
  const start = minutes(60)
  world.check("schedule a price", await schedule(start))
  world.check(
    "pricing with a scheduled change",
    await world.api.get("/v1/admin/products/pricing", { token })
  )
  world.check(
    "agent prices before a scheduled change",
    await world.api.get("/v1/agent-auth/prices", { token: agent.token })
  )
  assert.deepEqual(
    await world.db.query(
      `SELECT event_type, available_at = $1::timestamptz AS on_time
       FROM outbox_event WHERE available_at > now() + interval '1 minute'`,
      [start]
    ),
    [{ event_type: "PRODUCT_PRICING_POLICY_ACTIVATION_DUE", on_time: true }]
  )
})

testKnownProblem(
  world,
  14,
  "says so when another price already starts later",
  async () => {
    const { status } = await world.api.post(
      `/v1/admin/products/${productId}/pricing-policies`,
      {
        basePriceMinor: 1200,
        maximumRetailPriceMinor: 2200,
        effectiveFrom: minutes(30),
        reason: "In between",
      },
      { token: administrator.token, headers: idempotent() }
    )
    assert.equal(status, 409)
  }
)

test("audit trail and events", async () => {
  world.checkValue(
    "audit trail",
    await world.db.query(
      `SELECT action, entity_type, reason, safe_metadata FROM audit_event
       WHERE action ~ 'PRIC|PRODUCT' ORDER BY action, created_at`
    )
  )
  world.checkValue(
    "events",
    await world.db.query(
      `SELECT event_type, aggregate_type, aggregate_version,
         payload - 'requestId' AS payload
       FROM outbox_event ORDER BY event_type, created_at`
    )
  )
})

testFinish(world)
