import assert from "node:assert/strict"
import { test } from "node:test"
import { accepted, idempotent, testFinish, useWorld } from "../src/world.ts"

const world = useWorld("scheduled-prices")

test("a scheduled price starts on time and clamps agents", async () => {
  const administrator = await world.administrator()
  const agent = await world.agent()
  const productId = await world.productId("WASSCE")
  const policy = async (
    basePriceMinor: number,
    maximumRetailPriceMinor: number,
    minutes: number
  ) =>
    accepted(
      await world.api.post(
        `/v1/admin/products/${productId}/pricing-policies`,
        {
          basePriceMinor,
          maximumRetailPriceMinor,
          effectiveFrom: new Date(Date.now() + minutes * 60_000).toISOString(),
          reason: "Vendor price",
        },
        { token: administrator.token, headers: idempotent() }
      )
    )
  await policy(1000, 2000, -1)
  await world.price(agent, productId, 1400)
  await policy(1600, 2500, 60)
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
