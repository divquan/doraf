import assert from "node:assert/strict"
import { test } from "node:test"
import { HUBTEL } from "../src/keys.ts"
import {
  accepted,
  NO_ID,
  testFinish,
  useWorld,
  type Agent,
} from "../src/world.ts"

const world = useWorld("agents")
const auth = "/v1/agent-auth"
const phone = "0241112223"
let agent: Agent

/** A six-digit code that is not the one that was sent. */
const wrong = (code: string) => (code === "111111" ? "222222" : "111111")

test("registers an agent with a phone code", async () => {
  world.check(
    "registration with a bad phone",
    await world.api.post(`${auth}/login/otp`, { phone: "12345" })
  )
  const challenge = world.check(
    "registration code",
    await world.api.post(`${auth}/login/otp`, { phone })
  ).body
  const message = world.providers.hubtel.requests.at(-1)!
  const code = world.providers.hubtel.latestCode(phone)
  world.checkValue(
    "SMS request",
    JSON.parse(JSON.stringify(message.body).replace(code, "<code>"))
  )
  const credentials = `${HUBTEL.clientId}:${HUBTEL.clientSecret}`
  assert.equal(
    message.headers.authorization,
    `Basic ${Buffer.from(credentials).toString("base64")}`
  )
  world.secrets.add(phone.slice(1))

  const verify = { challengeId: challenge.challengeId, code }
  world.check(
    "registration with a wrong code",
    await world.api.post(`${auth}/login/verify`, {
      ...verify,
      code: wrong(code),
    })
  )
  world.check(
    "registration with a malformed code",
    await world.api.post(`${auth}/login/verify`, {
      ...verify,
      code: "1",
    })
  )
  const { registrationToken } = world.check(
    "registration verified",
    await world.api.post(`${auth}/login/verify`, verify)
  ).body
  world.check(
    "registration code used twice",
    await world.api.post(`${auth}/login/verify`, verify)
  )

  world.check(
    "completion with a wrong token",
    await world.api.post(`${auth}/registration/complete`, {
      registrationToken: "A".repeat(43),
      name: "Ama Mensah",
    })
  )
  world.check(
    "completion without a name",
    await world.api.post(`${auth}/registration/complete`, { registrationToken })
  )
  const completed = world.check(
    "completion",
    await world.api.post(`${auth}/registration/complete`, {
      registrationToken,
      name: "Ama Mensah",
    })
  ).body
  agent = {
    id: completed.agent.id,
    token: completed.token,
    phone,
    webSalesId: "",
  }
})

test("does not open a second store for a phone", async () => {
  const phone = "0241112224"
  const verify = async () => {
    const { body } = accepted(
      await world.api.post(`${auth}/login/otp`, { phone })
    )
    return accepted(
      await world.api.post(`${auth}/login/verify`, {
        challengeId: body.challengeId,
        code: world.providers.hubtel.latestCode(phone),
      })
    ).body.registrationToken as string
  }
  const complete = (registrationToken: string) =>
    world.api.post(`${auth}/registration/complete`, {
      registrationToken,
      name: "Two Tabs",
    })
  const [first, second] = [await verify(), await verify()]
  accepted(await complete(first))
  world.check("registration for a registered phone", await complete(second))
})

test("signs in with a phone code", async () => {
  const challenge = world.check(
    "login code",
    await world.api.post(`${auth}/login/otp`, { phone: "+233 24 111 2223" })
  ).body
  const code = world.providers.hubtel.latestCode(phone)
  world.check(
    "login with a wrong code",
    await world.api.post(`${auth}/login/verify`, {
      challengeId: challenge.challengeId,
      code: wrong(code),
    })
  )
  const session = world.check(
    "login",
    await world.api.post(`${auth}/login/verify`, {
      challengeId: challenge.challengeId,
      code,
    })
  ).body
  agent.token = session.token

  // A new number gets a code like any other, and the answer looks the same.
  const unknown = world.check(
    "login code for an unknown phone",
    await world.api.post(`${auth}/login/otp`, { phone: "0249999999" })
  ).body
  assert.deepEqual(Object.keys(unknown), Object.keys(challenge))
  assert.equal(world.providers.hubtel.codes("0249999999").length, 1)
  world.check(
    "login with a malformed phone",
    await world.api.post(`${auth}/login/otp`, { phone: "nope" })
  )
})

test("a code stops working after five wrong tries and when it expires", async () => {
  const other = await world.agent("Kofi Tries")
  const first = accepted(
    await world.api.post(`${auth}/login/otp`, { phone: other.phone })
  ).body
  const code = world.providers.hubtel.latestCode(other.phone)
  const statuses: number[] = []
  for (const attempt of Array(5).fill(wrong(code)).concat(code)) {
    const { status } = await world.api.post(`${auth}/login/verify`, {
      challengeId: first.challengeId,
      code: attempt,
    })
    statuses.push(status)
  }
  assert.deepEqual(statuses, [401, 401, 401, 401, 401, 401])

  const second = accepted(
    await world.api.post(`${auth}/login/otp`, { phone: other.phone })
  ).body
  await world.advance(6)
  world.check(
    "login with an expired code",
    await world.api.post(`${auth}/login/verify`, {
      challengeId: second.challengeId,
      code: world.providers.hubtel.latestCode(other.phone),
    })
  )
})

const codeWhileSmsIsDown = () => {
  world.providers.hubtel.once("POST /", { status: 500, body: {} })
  return world.api.post(`${auth}/login/otp`, { phone: "0247777777" })
}

test("says so when the SMS cannot be sent", async () => {
  assert.equal((await codeWhileSmsIsDown()).status, 503)
})

test("does not show callers what the SMS provider said", async () => {
  assert.doesNotMatch((await codeWhileSmsIsDown()).body.message, /hubtel/i)
})

test("session, onboarding, and sign out", async () => {
  const { token } = agent
  world.check("session", await world.api.get(`${auth}/session`, { token }))
  world.check("session without a token", await world.api.get(`${auth}/session`))
  world.check(
    "onboarding",
    await world.api.get(`${auth}/onboarding`, { token })
  )
  world.check(
    "onboarding without a token",
    await world.api.get(`${auth}/onboarding`)
  )
  for (const action of [
    "START",
    "STOREFRONT_CONFIGURED",
    "PRICES_CONFIGURED",
    "PRODUCTS_REVIEWED",
    "STOREFRONT_SHARED",
    "DISMISS",
    "COMPLETE",
  ]) {
    world.check(
      `onboarding ${action}`,
      await world.api.post(`${auth}/onboarding`, { action }, { token })
    )
  }
  world.check(
    "onboarding with an unknown action",
    await world.api.post(`${auth}/onboarding`, { action: "SKIP" }, { token })
  )

  const throwaway = await world.agent("Signs Out")
  world.check(
    "sign out",
    await world.api.post(`${auth}/logout`, undefined, {
      token: throwaway.token,
    })
  )
  assert.equal(
    (await world.api.get(`${auth}/session`, { token: throwaway.token })).status,
    401
  )
  world.check(
    "sign out without a token",
    await world.api.post(`${auth}/logout`)
  )
})

test("the storefront and its sales channel", async () => {
  const { token } = agent
  const channel = world.check(
    "sales channel",
    await world.api.get(`${auth}/sales-channel`, { token })
  ).body
  agent.webSalesId = channel.webSalesId
  world.check(
    "sales channel without a token",
    await world.api.get(`${auth}/sales-channel`)
  )
  world.check(
    "public channel with nothing on sale",
    await world.api.get(`/v1/sales-channels/web/${agent.webSalesId}`)
  )
  world.check(
    "public channel that does not exist",
    await world.api.get(`/v1/sales-channels/web/${"0".repeat(24)}`)
  )

  const path = "/v1/agent/storefront"
  world.check("storefront", await world.api.get(path, { token }))
  world.check("storefront without a token", await world.api.get(path))
  const settings = {
    slug: "ama-sells",
    storeName: "Ama Sells",
    tagline: "Checkers in a minute",
    logoUrl: "https://images.contract.test/logo.png",
    bannerUrl: "https://images.contract.test/banner.png",
    whatsappNumber: "0241112223",
    announcement: "Open every day",
  }
  world.check(
    "storefront updated",
    await world.api.patch(path, settings, { token })
  )
  world.check(
    "public channel by slug",
    await world.api.get("/v1/sales-channels/web/ama-sells")
  )
  world.check(
    "sales channel with a slug",
    await world.api.get(`${auth}/sales-channel`, { token })
  )
  world.check(
    "storefront fields cleared",
    await world.api.patch(
      path,
      { tagline: "", logoUrl: "", bannerUrl: "", announcement: "" },
      { token }
    )
  )
  const other = await world.agent("Second Seller")
  const refusals: Array<[string, object]> = [
    ["a slug in use", { slug: "ama-sells" }],
    ["a reserved slug", { slug: "admin" }],
    ["a malformed slug", { slug: "No Spaces!" }],
    ["an unknown field", { owner: "me" }],
  ]
  for (const [name, body] of refusals) {
    world.check(
      `storefront with ${name}`,
      await world.api.patch(path, body, { token: other.token })
    )
  }
})

test("refuses storefront details that would not work or be safe", async () => {
  const { token } = await world.agent("Careless Seller")
  const accepted: string[] = []
  for (const body of [
    { logoUrl: "javascript:alert(1)" },
    { bannerUrl: "http://images.contract.test/banner.png" },
    { themePreset: "NOPE" },
    { whatsappNumber: "123" },
    { slug: "ab" },
  ]) {
    const { status } = await world.api.patch("/v1/agent/storefront", body, {
      token,
    })
    if (status !== 400) accepted.push(Object.keys(body)[0]!)
  }
  assert.deepEqual(accepted, [])
})

test("a withdrawal code goes to the agent's phone", async () => {
  const other = await world.agent("Wants Money")
  const before = world.providers.hubtel.codes(other.phone).length
  accepted(
    await world.api.post(`${auth}/withdrawals/otp`, undefined, {
      token: other.token,
    })
  )
  assert.equal(
    world.providers.hubtel.codes(other.phone).length,
    before + 1,
    "the agent's phone received no code"
  )
})

test("withdrawal codes", async () => {
  const { token } = agent
  const challenge = world.check(
    "withdrawal code",
    await world.api.post(`${auth}/withdrawals/otp`, undefined, { token })
  ).body
  world.check(
    "withdrawal code without a session",
    await world.api.post(`${auth}/withdrawals/otp`)
  )
  const verify = (body: object, session = token) =>
    world.api.post(
      `${auth}/withdrawals/verify`,
      { challengeId: challenge.challengeId, ...body },
      { token: session }
    )
  world.check("withdrawal with a wrong code", await verify({ code: "000000" }))
  world.check("withdrawal with a malformed code", await verify({ code: "x" }))
  assert.match(await world.withdrawalToken(agent), /^[\w-]{43}$/)
  const other = await world.agent("Someone Else")
  world.check(
    "withdrawal code of another agent",
    await verify({ code: "000000" }, other.token)
  )
})

test("agents with no sales", async () => {
  const { token } = agent
  for (const name of ["orders", "sales-summary", "prices"]) {
    world.check(
      `empty ${name}`,
      await world.api.get(`${auth}/${name}`, { token })
    )
    world.check(
      `${name} without a token`,
      await world.api.get(`${auth}/${name}`)
    )
  }
})

test("administrators read, suspend, and restore agents", async () => {
  const administrator = await world.administrator()
  const { token } = administrator
  const path = `/v1/admin/agents/${agent.id}`
  for (const [name, suffix] of [
    ["detail", ""],
    ["summary", "/summary"],
    ["orders", "/orders"],
  ] as const) {
    world.check(
      `admin agent ${name}`,
      await world.api.get(path + suffix, { token })
    )
    world.check(
      `admin agent ${name} for nobody`,
      await world.api.get(`/v1/admin/agents/${NO_ID}${suffix}`, { token })
    )
  }
  for (const suffix of ["/summary", "/orders", ""]) {
    assert.equal(
      (await world.api.get(path + suffix)).status,
      401,
      `${suffix} needs a session`
    )
  }
  world.check(
    "admin agent with a malformed ID",
    await world.api.get("/v1/admin/agents/nobody", { token })
  )

  const support = await world.support(administrator)
  world.check(
    "suspend as support",
    await world.api.post(
      `${path}/suspend`,
      { reason: "Not allowed" },
      { token: support.token }
    )
  )
  world.check(
    "suspend without a reason",
    await world.api.post(`${path}/suspend`, {}, { token })
  )
  world.check(
    "suspend",
    await world.api.post(`${path}/suspend`, { reason: "Review" }, { token })
  )
  world.check(
    "suspend twice",
    await world.api.post(`${path}/suspend`, { reason: "Review" }, { token })
  )
  world.check(
    "session of a suspended agent",
    await world.api.get(`${auth}/session`, { token: agent.token })
  )
  world.check(
    "public channel of a suspended agent",
    await world.api.get(`/v1/sales-channels/web/${agent.webSalesId}`)
  )
  world.check(
    "restore",
    await world.api.post(`${path}/restore`, { reason: "Cleared" }, { token })
  )
  world.check(
    "restore twice",
    await world.api.post(`${path}/restore`, { reason: "Cleared" }, { token })
  )
  world.check(
    "restore nobody",
    await world.api.post(
      `/v1/admin/agents/${NO_ID}/restore`,
      { reason: "Cleared" },
      { token }
    )
  )
})

testFinish(world)
