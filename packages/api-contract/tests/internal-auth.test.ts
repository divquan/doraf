import assert from "node:assert/strict"
import { test } from "node:test"
import { Passkey } from "../src/authenticator.ts"
import { RELYING_PARTY } from "../src/keys.ts"
import {
  accepted,
  NO_ID,
  testFinish,
  useWorld,
  type Administrator,
} from "../src/world.ts"

const world = useWorld("internal-auth")
const auth = "/v1/internal-auth"

let administrator: Administrator
let passkey: Passkey

test("enrolls the first administrator with a passkey", async () => {
  const created = await world.running.bootstrapAdministrator("First Admin")
  world.checkValue("bootstrap", created)
  await assert.rejects(world.running.bootstrapAdministrator("Second Admin"))

  const enrollment = {
    enrollmentToken: created.enrollmentToken,
    credentialName: "Office key",
  }
  world.check(
    "registration options with a wrong token",
    await world.api.post(`${auth}/passkeys/registration/options`, {
      ...enrollment,
      enrollmentToken: "A".repeat(43),
    })
  )
  world.check(
    "registration options with a malformed body",
    await world.api.post(`${auth}/passkeys/registration/options`, {})
  )
  const options = world.check(
    "registration options",
    await world.api.post(`${auth}/passkeys/registration/options`, enrollment)
  ).body

  passkey = new Passkey(RELYING_PARTY)
  const response = passkey.register(options.options.challenge)
  world.check(
    "registration from another origin",
    await world.api.post(`${auth}/passkeys/registration/verify`, {
      ceremonyId: options.ceremonyId,
      response: passkey.register(
        options.options.challenge,
        "https://elsewhere.test"
      ),
    })
  )
  world.check(
    "registration for an unknown ceremony",
    await world.api.post(`${auth}/passkeys/registration/verify`, {
      ceremonyId: NO_ID,
      response,
    })
  )
  const retry = accepted(
    await world.api.post(`${auth}/passkeys/registration/options`, enrollment)
  ).body
  world.check(
    "registration",
    await world.api.post(`${auth}/passkeys/registration/verify`, {
      ceremonyId: retry.ceremonyId,
      response: passkey.register(retry.options.challenge),
    })
  )
  world.check(
    "registration options with a used token",
    await world.api.post(`${auth}/passkeys/registration/options`, enrollment)
  )
})

test("signs in, reads the session, and signs out", async () => {
  const options = world.check(
    "authentication options",
    await world.api.post(`${auth}/passkeys/authentication/options`)
  ).body
  const response = passkey.authenticate(options.options.challenge)
  const session = world.check(
    "authentication",
    await world.api.post(`${auth}/passkeys/authentication/verify`, {
      ceremonyId: options.ceremonyId,
      response,
    })
  ).body
  world.check(
    "authentication replayed",
    await world.api.post(`${auth}/passkeys/authentication/verify`, {
      ceremonyId: options.ceremonyId,
      response,
    })
  )

  const again = accepted(
    await world.api.post(`${auth}/passkeys/authentication/options`)
  ).body
  world.check(
    "authentication with an unknown passkey",
    await world.api.post(`${auth}/passkeys/authentication/verify`, {
      ceremonyId: again.ceremonyId,
      response: new Passkey(RELYING_PARTY).authenticate(
        again.options.challenge
      ),
    })
  )
  world.check(
    "authentication with a malformed body",
    await world.api.post(`${auth}/passkeys/authentication/verify`, {
      ceremonyId: "x",
    })
  )

  const { token } = session
  world.check("session", await world.api.get(`${auth}/session`, { token }))
  world.check("session without a token", await world.api.get(`${auth}/session`))
  world.check(
    "session with a wrong token",
    await world.api.get(`${auth}/session`, { token: "A".repeat(43) })
  )
  world.check(
    "sign out",
    await world.api.post(`${auth}/logout`, undefined, { token })
  )
  world.check(
    "session after sign out",
    await world.api.get(`${auth}/session`, { token })
  )
  world.check(
    "sign out without a token",
    await world.api.post(`${auth}/logout`)
  )
})

test("a session ends", async () => {
  const token = await world.signIn(passkey)
  await world.advance(13 * 60)
  world.check(
    "session after its limit",
    await world.api.get(`${auth}/session`, { token })
  )
  administrator = { id: "", token: await world.signIn(passkey) }
})

test("administrators add staff, and support staff cannot", async () => {
  const { token } = administrator
  const user = {
    displayName: "Support Person",
    role: "SUPPORT",
    reason: "New colleague",
  }
  const created = world.check(
    "create a user",
    await world.api.post("/v1/admin/internal-users", user, { token })
  ).body
  world.check(
    "create a user with a bad role",
    await world.api.post(
      "/v1/admin/internal-users",
      { ...user, role: "OWNER" },
      { token }
    )
  )
  world.check(
    "create a user without a session",
    await world.api.post("/v1/admin/internal-users", user)
  )

  const tokens = `/v1/admin/internal-users/${created.userId}/enrollment-tokens`
  const reissued = world.check(
    "reissue an enrollment token",
    await world.api.post(tokens, { reason: "Lost the first" }, { token })
  ).body
  world.check(
    "reissue for an unknown user",
    await world.api.post(
      `/v1/admin/internal-users/${NO_ID}/enrollment-tokens`,
      { reason: "Nobody" },
      { token }
    )
  )
  world.check(
    "reissue without a reason",
    await world.api.post(tokens, {}, { token })
  )
  world.check(
    "the replaced enrollment token",
    await world.api.post(`${auth}/passkeys/registration/options`, {
      enrollmentToken: created.enrollmentToken,
      credentialName: "Old",
    })
  )

  const supportKey = await world.enroll(reissued.enrollmentToken)
  const support = await world.signIn(supportKey)
  world.check(
    "session for support",
    await world.api.get(`${auth}/session`, { token: support })
  )
  world.check(
    "create a user as support",
    await world.api.post("/v1/admin/internal-users", user, { token: support })
  )
  world.checkValue(
    "audit trail",
    await world.db.query(
      `SELECT action, entity_type, actor_role, reason FROM audit_event
       ORDER BY created_at, action`
    )
  )
})

testFinish(world)
