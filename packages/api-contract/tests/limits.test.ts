import assert from "node:assert/strict"
import { test } from "node:test"
import { allowed, type Limited } from "../src/limits.ts"
import {
  accepted,
  testFinish,
  testKnownProblem,
  useWorld,
} from "../src/world.ts"

const world = useWorld("limits")
const passkeys = "/v1/internal-auth/passkeys"
const options = `${passkeys}/authentication/options`

test("limits how often one address can try to sign in as staff", async () => {
  const limited: Limited[] = [
    ["enrollment", 10, "POST", `${passkeys}/registration/verify`],
    ["sign-in options", 10, "POST", options],
    ["sign-in", 10, "POST", `${passkeys}/authentication/verify`],
  ]
  for (const route of limited) {
    assert.equal(await allowed(world, route, "192.0.2.1"), route[1], route[0])
  }
  accepted(await world.api.post(options))
})

testKnownProblem(
  world,
  10,
  "applies the limit each staff route asks for",
  async () => {
    const limited: Limited[] = [
      ["enrollment options", 5, "POST", `${passkeys}/registration/options`],
      ["staff session", 20, "GET", "/v1/internal-auth/session"],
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

testKnownProblem(
  world,
  2,
  "staff who share the web app do not share a limit",
  async () => {
    const seen: number[] = []
    for (let person = 1; person <= 12; person += 1) {
      const { status } = await world.api.post(options, undefined, {
        headers: {
          "x-forwarded-for": "",
          ...world.target.webAppHeaders(`198.51.100.${person}`),
        },
      })
      seen.push(status)
    }
    assert.ok(!seen.includes(429), "a person was turned away")
  }
)

/** Sends 40 login codes, and says whether the API ever refused. */
async function refusesCodes(
  request: (call: number) => { phone: string; address: string }
): Promise<boolean> {
  for (let call = 0; call < 40; call += 1) {
    const { phone, address } = request(call)
    const { status } = await world.api.post(
      "/v1/agent-auth/login/otp",
      { phone },
      { headers: world.target.directCallerHeaders(address) }
    )
    if (status === 429) return true
  }
  return false
}

testKnownProblem(world, 3, "limits codes to one phone", async () => {
  const { phone } = await world.agent()
  assert.ok(
    await refusesCodes((call) => ({ phone, address: `192.0.2.${100 + call}` })),
    "40 codes were sent to one phone in a row"
  )
})

testKnownProblem(world, 3, "limits codes from one address", async () => {
  assert.ok(
    await refusesCodes((call) => ({
      phone: `0245${100_000 + call}`,
      address: "192.0.2.77",
    })),
    "one address asked for 40 codes in a row"
  )
})

testFinish(world)
