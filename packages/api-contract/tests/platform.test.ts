import assert from "node:assert/strict"
import { test } from "node:test"
import { testFinish, useWorld } from "../src/world.ts"

const world = useWorld("platform")

test("health and catalog", async () => {
  world.check("live", await world.api.get("/health/live"))
  world.check("ready", await world.api.get("/health/ready"))
  world.check(
    "catalog with nothing on sale",
    await world.api.get("/v1/catalog/products")
  )
  await world.db.query(
    "UPDATE product SET status = 'ACTIVE' WHERE code <> 'BECE'"
  )
  world.check("catalog", await world.api.get("/v1/catalog/products"))
})

test("returns the request ID it was given, or a new one", async () => {
  const given = await fetch(`${world.running.url}/health/live`, {
    headers: { "x-request-id": "contract-request" },
  })
  assert.equal(given.headers.get("x-request-id"), "contract-request")
  const created = await fetch(`${world.running.url}/health/live`)
  assert.match(created.headers.get("x-request-id") ?? "", /^[\w-]{10,100}$/)
})

test("unknown routes and malformed bodies", async () => {
  const missing = await fetch(`${world.running.url}/v1/nothing-here`)
  assert.equal(missing.status, 404)
  world.checkValue("unknown route", await missing.json())
  const malformed = await world.api.call("POST", "/v1/agent-auth/login/otp", {
    rawBody: "{",
  })
  assert.equal(malformed.status, 400)
  assert.equal(typeof malformed.body.message, "string")
  const tooLarge = await world.api.post("/v1/agent-auth/login/otp", {
    phone: "0".repeat(200_000),
  })
  assert.equal(tooLarge.status, 413)
  world.check(
    "unknown field",
    await world.api.post("/v1/agent-auth/login/otp", {
      phone: "0241234567",
      admin: true,
    })
  )
})

testFinish(world)
