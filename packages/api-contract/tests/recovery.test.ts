import assert from "node:assert/strict"
import { test } from "node:test"
import { allowed, type Limited } from "../src/limits.ts"
import {
  testFinish,
  testKnownProblem,
  useWorld,
  type Order,
} from "../src/world.ts"

const world = useWorld("recovery")
const { hubtel } = world.providers

let order: Order

test("sells vouchers", async () => {
  const administrator = await world.administrator()
  const agent = await world.agent()
  const productId = await world.stock(administrator, "WASSCE", 2)
  await world.price(agent, productId)
  order = await world.sell(agent, productId, 2)
  await world.settle()
})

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

test("limits how often one address can try a code", async () => {
  const route: Limited = [
    "recovery code",
    10,
    "POST",
    "/v1/buyer-recovery/verify",
  ]
  assert.equal(await allowed(world, route, "192.0.2.1"), route[1])
})

testKnownProblem(
  world,
  10,
  "applies the limit each route asks for",
  async () => {
    const limited: Limited[] = [
      ["recovery request", 5, "POST", "/v1/buyer-recovery/request"],
      ["recovered vouchers", 20, "GET", "/v1/buyer-recovery/vouchers"],
    ]
    const actual: Array<[string, number]> = []
    for (const route of limited) {
      actual.push([route[0], await allowed(world, route, "192.0.2.2")])
    }
    assert.deepEqual(
      actual,
      limited.map(([name, limit]) => [name, limit])
    )
  }
)

testFinish(world)
