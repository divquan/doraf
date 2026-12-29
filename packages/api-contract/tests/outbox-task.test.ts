import assert from "node:assert/strict"
import { randomUUID } from "node:crypto"
import { test } from "node:test"
import type { ApiResponse } from "../src/client.ts"
import { NO_ID, testFinish, useWorld } from "../src/world.ts"

const world = useWorld("outbox-task")

test("the outbox task endpoint only accepts its own caller", async (context) => {
  const task = world.running.outboxTask
  if (!task) return context.skip("The target runs its outbox internally")

  const send = async (
    token: string | null,
    body: object
  ): Promise<ApiResponse> => {
    const response = await fetch(task.url, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        ...(token ? { authorization: `Bearer ${token}` } : {}),
      },
      body: JSON.stringify(body),
    })
    return world.api.record(
      "POST",
      "/internal/tasks/outbox",
      response,
      await response.text()
    )
  }
  const claimToken = randomUUID()
  const eventId = await world.db.value<string>(
    `INSERT INTO outbox_event
       (event_type, aggregate_type, aggregate_id, aggregate_version, state,
        claim_token, claimed_at, lease_until, attempt_count)
     VALUES ('AGENT_RETAIL_PRICE_SET', 'AGENT_PRODUCT_PRICE', $1, 1, 'QUEUED',
             $2, now(), now() + interval '1 minute', 1)
     RETURNING id`,
    [randomUUID(), claimToken]
  )
  const body = { eventId, claimToken, eventType: "AGENT_RETAIL_PRICE_SET" }

  world.check("task without a token", await send(null, body))
  world.check("task with a bad token", await send("forged", body))
  world.check(
    "task for another audience",
    await send("contract-wrong-audience", body)
  )
  world.check(
    "task from another account",
    await send("contract-wrong-account", body)
  )
  world.check("task with a bad body", await send(task.token, { eventId: "x" }))
  world.check(
    "task for an unknown event",
    await send(task.token, { ...body, eventId: NO_ID })
  )
  world.check("task", await send(task.token, body))
  world.check("task delivered twice", await send(task.token, body))
  assert.equal(
    await world.db.value("SELECT state FROM outbox_event WHERE id = $1", [
      eventId,
    ]),
    "DISPATCHED"
  )
})

testFinish(world)
