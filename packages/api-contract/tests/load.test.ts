import assert from "node:assert/strict"
import { test } from "node:test"
import type { ApiResponse } from "../src/client.ts"
import {
  accepted,
  idempotent,
  NO_ID,
  sleep,
  testFinish,
  testKnownProblem,
  useWorld,
  type Administrator,
  type Agent,
} from "../src/world.ts"

const world = useWorld("load")

let administrator: Administrator
let agent: Agent
let wassce: string
let novdec: string

test("sets up a shop", async () => {
  administrator = await world.administrator()
  agent = await world.agent()
  wassce = await world.stock(administrator, "WASSCE", 40)
  novdec = await world.stock(administrator, "NOVDEC_PRIVATE", 1)
  await world.price(agent, wassce)
  await world.price(agent, novdec)
  await world.settle()
})

/** Different buyers pressing "Pay" at the same moment. */
function rush(buyers: number, productId: string): Promise<ApiResponse[]> {
  return Promise.all(
    Array.from({ length: buyers }, () =>
      world.checkout(agent, world.checkoutBody(productId))
    )
  )
}

const statuses = (responses: ApiResponse[]) =>
  responses.map(({ status }) => status).sort()

testKnownProblem(
  world,
  1,
  "20 buyers at once all get an order when there is stock",
  async () => {
    const responses = await rush(20, wassce)
    const refused = statuses(responses).filter((status) => status !== 201)
    assert.deepEqual(refused, [], `${refused.length} of 20 were turned away`)
  }
)

test("sells the last voucher to one buyer only", async () => {
  const responses = await rush(10, novdec)
  const sold = responses.filter(({ status }) => status === 201).length
  assert.ok(sold <= 1, `${sold} buyers got the last voucher`)
  assert.equal(
    await world.db.value(
      `SELECT count(*)::int FROM inventory_reservation
       WHERE product_id = $1 AND state = 'ACTIVE'`,
      [novdec]
    ),
    sold
  )
  if (!world.target.knownProblems.has(1)) {
    assert.deepEqual(statuses(responses), [201, ...Array(9).fill(409)])
  }
})

test("never promises one voucher to two buyers", async () => {
  const promised = await world.db.query(
    `SELECT i.voucher_id, count(*)::int AS buyers
     FROM inventory_reservation_item i
     JOIN inventory_reservation r ON r.id = i.reservation_id
     WHERE r.state = 'ACTIVE' GROUP BY 1`
  )
  assert.ok(promised.length > 0)
  assert.deepEqual(
    promised.filter(({ buyers }) => buyers !== 1),
    []
  )
})

const order = () =>
  `/v1/sales-channels/web/${agent.webSalesId}/orders/DRF-${"0".repeat(24)}`

type Limited = [name: string, limit: number, method: string, path: string]

/** Calls until the answer is 429, and says how many were allowed. */
async function allowed(
  [name, , method, path]: Limited,
  ip: string
): Promise<number> {
  const headers = world.target.directCallerHeaders(ip)
  const body = method === "POST" ? {} : undefined
  for (let count = 0; count < 40; count += 1) {
    const response = await world.api.call(method, path, { body, headers })
    if (response.status === 429) {
      if (name === "checkout") world.check("too many requests", response)
      return count
    }
  }
  return Infinity
}

const passkeys = "/v1/internal-auth/passkeys"

test("limits how often one address can call", async () => {
  const limited: Limited[] = [
    ["checkout", 10, "POST", order().replace(/\/DRF.*/, "")],
    ["payment check", 10, "POST", `${order()}/verify`],
    ["payment retry", 10, "POST", `${order()}/retry`],
    ["voucher reveal", 10, "POST", `${order()}/reveal`],
    ["recovery code", 10, "POST", "/v1/buyer-recovery/verify"],
    ["enrollment", 10, "POST", `${passkeys}/registration/verify`],
    ["sign-in options", 10, "POST", `${passkeys}/authentication/options`],
    ["sign-in", 10, "POST", `${passkeys}/authentication/verify`],
  ]
  for (const route of limited) {
    assert.equal(await allowed(route, "192.0.2.1"), route[1], route[0])
  }
  accepted(await world.api.post(`${passkeys}/authentication/options`))
})

testKnownProblem(
  world,
  10,
  "applies the limit each route asks for",
  async () => {
    const limited: Limited[] = [
      ["order status", 30, "GET", order()],
      ["recovery request", 5, "POST", "/v1/buyer-recovery/request"],
      ["recovered vouchers", 20, "GET", "/v1/buyer-recovery/vouchers"],
      ["enrollment options", 5, "POST", `${passkeys}/registration/options`],
      ["staff session", 20, "GET", "/v1/internal-auth/session"],
    ]
    const actual: Array<[string, number]> = []
    for (const route of limited) {
      actual.push([route[0], await allowed(route, "192.0.2.2")])
    }
    assert.deepEqual(
      actual,
      limited.map(([name, limit]) => [name, limit])
    )
  }
)

testKnownProblem(
  world,
  2,
  "buyers who share the web app do not share a limit",
  async () => {
    const responses: ApiResponse[] = []
    for (let buyer = 1; buyer <= 12; buyer += 1) {
      responses.push(
        await world.api.post(`${order()}/reveal`, undefined, {
          headers: {
            "x-forwarded-for": "",
            ...world.target.webAppHeaders(`198.51.100.${buyer}`),
          },
        })
      )
    }
    assert.ok(!statuses(responses).includes(429), "a buyer was turned away")
  }
)

testKnownProblem(world, 3, "limits phone codes", async () => {
  const headers = world.target.directCallerHeaders("192.0.2.77")
  const seen: number[] = []
  for (let call = 0; call < 40; call += 1) {
    const { status } = await world.api.post(
      "/v1/agent-auth/login/otp",
      { phone: agent.phone },
      { headers }
    )
    seen.push(status)
  }
  assert.ok(seen.includes(429), "40 codes were sent to one phone in a row")
})

const waiting = () =>
  world.db.value<number>(
    `SELECT count(*)::int FROM outbox_event
     WHERE event_type = 'AGENT_RETAIL_PRICE_SET' AND state = 'PENDING'`
  )

testKnownProblem(
  world,
  4,
  "work that arrives during other work is not left for the repair job",
  async () => {
    const agents = [
      await world.agent("First"),
      await world.agent("Second"),
      await world.agent("Third"),
    ]
    await world.settle()
    for (let round = 0; round < 10; round += 1) {
      // Each change lands while the one before it is still being published.
      await Promise.all(
        agents.map(async ({ token }, index) => {
          await sleep(index * 15)
          await world.api.post(
            `/v1/agent-auth/prices/${wassce}`,
            { retailPriceMinor: 1500 + round },
            { token, headers: idempotent() }
          )
        })
      )
      for (let waited = 0; (await waiting()) > 0; waited += 50) {
        assert.ok(
          waited < 1_500,
          "an event was still waiting after 1.5 seconds"
        )
        await sleep(50)
      }
    }
  }
)

testKnownProblem(
  world,
  5,
  "a lowered price is handled in the end",
  async () => {
    await world.settle()
    accepted(
      await world.api.post(
        `/v1/admin/products/${wassce}/agent-overrides/${agent.id}`,
        {
          maximumRetailPriceMinor: 1200,
          effectiveFrom: new Date(Date.now() - 1000).toISOString(),
          reason: "Lower the price",
        },
        { token: administrator.token, headers: idempotent() }
      )
    )
    await world.running.runJob("outbox-repair")
    await sleep(1_000)
    assert.deepEqual(
      await world.db.query(
        `SELECT DISTINCT event_type FROM outbox_event
       WHERE state = 'PENDING' AND available_at <= now()`
      ),
      []
    )
  }
)

test("an unknown ID is refused everywhere the same way", async () => {
  world.check(
    "a malformed product ID",
    await world.api.post(
      `/v1/admin/products/${NO_ID}x/status`,
      { status: "ACTIVE", reason: "Bad address" },
      { token: administrator.token }
    )
  )
})

testFinish(world)
