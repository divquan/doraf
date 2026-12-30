import assert from "node:assert/strict"
import { randomUUID } from "node:crypto"
import { mkdtempSync, readFileSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { after, before, test } from "node:test"
import { Passkey } from "./authenticator.ts"
import { ApiClient, type ApiResponse, type CallOptions } from "./client.ts"
import { TestDatabase } from "./database.ts"
import { Expected } from "./golden.ts"
import { RELYING_PARTY } from "./keys.ts"
import { FakeProviders, type ProviderRoutes } from "./providers.ts"
import type { RunningApi } from "./target.ts"
import { selectedTarget } from "./targets/index.ts"

export const NO_ID = "00000000-0000-4000-8000-000000000000"

export interface Agent {
  id: string
  token: string
  phone: string
  webSalesId: string
}

export interface Administrator {
  id: string
  token: string
}

export interface Order {
  reference: string
  paymentReference: string
  checkoutToken: string
  /** /v1/sales-channels/web/<id>/orders/<reference> */
  path: string
  body: ApiResponse["body"]
}

/**
 * One running API with its own database and fake providers. Tests in a file
 * share it and run in order.
 */
export class World {
  readonly providers = new FakeProviders()
  readonly target = selectedTarget()
  api!: ApiClient
  running!: RunningApi
  providerRoutes!: ProviderRoutes
  db!: TestDatabase
  /** Values that must never reach the logs. */
  readonly secrets = new Set<string>()
  private readonly expected: Expected
  private readonly directory = mkdtempSync(join(tmpdir(), "api-contract-log-"))
  readonly logFile = join(this.directory, "api.log")
  private phones = 0

  constructor(readonly name: string) {
    this.expected = new Expected(name)
  }

  async start(): Promise<void> {
    this.db = await TestDatabase.create()
    this.providerRoutes = await this.providers.start()
    this.running = await this.target.start({
      databaseUrl: this.db.url,
      providers: this.providerRoutes,
      logFile: this.logFile,
    })
    this.api = new ApiClient(this.running.url, (ip) =>
      this.target.directCallerHeaders(ip)
    )
  }

  async stop(): Promise<void> {
    await this.running?.stop()
    await this.providers.stop()
    await this.db?.drop()
    this.api?.saveCoverage()
    rmSync(this.directory, { recursive: true })
  }

  /**
   * Checks a response against the recorded one, and returns it. A server error
   * fails unless the test names it, so recording cannot save one by accident.
   */
  check(
    name: string,
    response: ApiResponse,
    allowedServerError?: number
  ): ApiResponse {
    if (response.status >= 500 && response.status !== allowedServerError) {
      const log = readFileSync(this.logFile, "utf8")
        .split("\n")
        .filter((line) => /error|warn/i.test(line))
        .slice(-10)
      assert.fail(
        `${name}: ${response.route} returned ${response.status}\n${log.join("\n")}`
      )
    }
    this.expected.matchResponse(name, response)
    return response
  }

  /** Checks anything else, such as database rows or a provider request. */
  checkValue(name: string, value: unknown): void {
    this.expected.match(name, value)
  }

  finish(): void {
    this.expected.finish()
    const log = readFileSync(this.logFile, "utf8")
    const leaked = [...this.secrets].filter((secret) => log.includes(secret))
    assert.deepEqual(leaked, [], "Secrets appeared in the API's logs")
  }

  // --- Administrators ------------------------------------------------------

  async administrator(): Promise<Administrator> {
    const { userId, enrollmentToken } =
      await this.running.bootstrapAdministrator("Contract Administrator")
    const passkey = await this.enroll(enrollmentToken)
    return { id: userId, token: await this.signIn(passkey) }
  }

  async support(administrator: Administrator): Promise<Administrator> {
    const { body } = accepted(
      await this.api.post(
        "/v1/admin/internal-users",
        {
          displayName: "Contract Support",
          role: "SUPPORT",
          reason: "Contract suite",
        },
        { token: administrator.token }
      )
    )
    const passkey = await this.enroll(body.enrollmentToken)
    return { id: body.userId, token: await this.signIn(passkey) }
  }

  async enroll(enrollmentToken: string): Promise<Passkey> {
    this.secrets.add(enrollmentToken)
    const { body } = accepted(
      await this.api.post("/v1/internal-auth/passkeys/registration/options", {
        enrollmentToken,
        credentialName: "Contract key",
      })
    )
    const passkey = new Passkey(RELYING_PARTY)
    accepted(
      await this.api.post("/v1/internal-auth/passkeys/registration/verify", {
        ceremonyId: body.ceremonyId,
        response: passkey.register(body.options.challenge),
      })
    )
    return passkey
  }

  async signIn(passkey: Passkey): Promise<string> {
    const { body: options } = accepted(
      await this.api.post("/v1/internal-auth/passkeys/authentication/options")
    )
    const { body } = accepted(
      await this.api.post("/v1/internal-auth/passkeys/authentication/verify", {
        ceremonyId: options.ceremonyId,
        response: passkey.authenticate(options.options.challenge),
      })
    )
    this.secrets.add(body.token)
    return body.token as string
  }

  // --- Agents --------------------------------------------------------------

  nextPhone(): string {
    this.phones += 1
    return `024${String(1_000_000 + this.phones * 37)}`
  }

  async agent(
    name = "Contract Agent",
    phone = this.nextPhone()
  ): Promise<Agent> {
    this.secrets.add(phone.slice(1))
    const { body: challenge } = accepted(
      await this.api.post("/v1/agent-auth/registration/otp", { phone })
    )
    const { body: verified } = accepted(
      await this.api.post("/v1/agent-auth/registration/verify", {
        challengeId: challenge.challengeId,
        code: this.providers.hubtel.latestCode(phone),
      })
    )
    const { body } = accepted(
      await this.api.post("/v1/agent-auth/registration/complete", {
        registrationToken: verified.registrationToken,
        name,
      })
    )
    this.secrets.add(body.token)
    const { body: channel } = accepted(
      await this.api.get("/v1/agent-auth/sales-channel", { token: body.token })
    )
    return {
      id: body.agent.id,
      token: body.token,
      phone,
      webSalesId: channel.webSalesId,
    }
  }

  async productId(code: string): Promise<string> {
    return this.db.value("SELECT id FROM product WHERE code = $1", [code])
  }

  // --- Selling -------------------------------------------------------------

  /** Prices a product, stocks it, and puts it on sale. */
  async stock(
    administrator: Administrator,
    code: string,
    count: number
  ): Promise<string> {
    const productId = await this.productId(code)
    const token = administrator.token
    accepted(
      await this.api.post(
        `/v1/admin/products/${productId}/pricing-policies`,
        {
          basePriceMinor: 1000,
          maximumRetailPriceMinor: 2000,
          effectiveFrom: new Date(Date.now() - 60_000).toISOString(),
          reason: "Contract suite",
        },
        { token, headers: idempotent() }
      )
    )
    await this.importVouchers(administrator, productId, count)
    accepted(
      await this.api.post(
        `/v1/admin/products/${productId}/status`,
        { status: "ACTIVE", reason: "Contract suite" },
        { token }
      )
    )
    return productId
  }

  private vouchers = 0

  async importVouchers(
    administrator: Administrator,
    productId: string,
    count: number
  ): Promise<string> {
    const entries = Array.from({ length: count }, () => {
      this.vouchers += 1
      const number = String(this.vouchers).padStart(6, "0")
      const entry = {
        serialNumber: `CONTRACT${number}`,
        pin: `987654${number}`,
      }
      this.secrets.add(entry.pin)
      return entry
    })
    const { body } = accepted(
      await this.api.post(
        "/v1/admin/inventory/imports",
        {
          productId,
          vendorName: "Contract Vendor",
          vendorReference: `BATCH-${this.vouchers}`,
          acquisitionDate: "2026-01-15",
          unitAcquisitionCostMinor: "800",
          reason: "Contract suite",
          entries,
        },
        { token: administrator.token }
      )
    )
    return body.batchId as string
  }

  async price(
    agent: Agent,
    productId: string,
    retailPriceMinor = 1500
  ): Promise<void> {
    accepted(
      await this.api.post(
        `/v1/agent-auth/prices/${productId}`,
        { retailPriceMinor },
        { token: agent.token, headers: idempotent() }
      )
    )
  }

  checkoutBody(productId: string, quantity = 1, phone = "0241234567") {
    this.secrets.add(phone.slice(1))
    return {
      productId,
      quantity,
      deliveryPhone: phone,
      deliveryPhoneConfirmation: phone,
    }
  }

  checkout(
    agent: Agent,
    body: object,
    options: CallOptions = {}
  ): Promise<ApiResponse> {
    return this.api.post(
      `/v1/sales-channels/web/${agent.webSalesId}/orders`,
      body,
      { ...options, headers: { ...idempotent(), ...options.headers } }
    )
  }

  order(agent: Agent, response: ApiResponse): Order {
    const { body } = accepted(response)
    this.secrets.add(body.checkoutAccessToken)
    return {
      reference: body.orderReference,
      paymentReference: body.payment.reference,
      checkoutToken: body.checkoutAccessToken,
      path: `/v1/sales-channels/web/${agent.webSalesId}/orders/${body.orderReference}`,
      body,
    }
  }

  async placeOrder(
    agent: Agent,
    productId: string,
    quantity = 1
  ): Promise<Order> {
    return this.order(
      agent,
      await this.checkout(agent, this.checkoutBody(productId, quantity))
    )
  }

  /** Marks the payment paid at Paystack and sends the signed webhook. */
  pay(paymentReference: string): Promise<ApiResponse> {
    this.providers.paystack.transaction(paymentReference).status = "success"
    return this.webhook(
      "charge.success",
      this.providers.paystack.transaction(paymentReference)
    )
  }

  webhook(event: string, data: object): Promise<ApiResponse> {
    const { body, signature } = this.providers.paystack.webhook(event, data)
    return this.api.call("POST", "/v1/payments/paystack/webhook", {
      rawBody: body,
      headers: { "x-paystack-signature": signature },
    })
  }

  async sell(agent: Agent, productId: string, quantity = 1): Promise<Order> {
    const order = await this.placeOrder(agent, productId, quantity)
    accepted(await this.pay(order.paymentReference))
    return order
  }

  /** Signs a withdrawal the way an agent does, with a fresh phone code. */
  async withdrawalToken(agent: Agent): Promise<string> {
    const { body: challenge } = accepted(
      await this.api.post("/v1/agent-auth/withdrawals/otp", undefined, {
        token: agent.token,
      })
    )
    // Reads the last message whoever it went to, because problem 8 sends it to
    // an empty number.
    const { Content } = this.providers.hubtel.requests.at(-1)!.body as {
      Content: string
    }
    const { body } = accepted(
      await this.api.post(
        "/v1/agent-auth/withdrawals/verify",
        {
          challengeId: challenge.challengeId,
          code: /code is (\d{6})/.exec(Content)![1],
        },
        { token: agent.token }
      )
    )
    return body.withdrawalToken as string
  }

  // --- Background work -----------------------------------------------------

  /**
   * Waits until no outbox event is due. Runs the repair job when something is
   * still waiting after a second, because the current API can miss one
   * (problem 4). Event types without a consumer are ignored (problem 5).
   */
  async settle(): Promise<void> {
    const started = Date.now()
    let repaired = 0
    for (;;) {
      const due = await this.dueEvents()
      if (due.length === 0) return
      const waited = Date.now() - started
      if (waited > 15_000) {
        throw new Error(`Outbox did not settle: ${JSON.stringify(due)}`)
      }
      if (waited > 1_000 * (repaired + 1)) {
        repaired += 1
        await this.running.runJob("outbox-repair")
      }
      await sleep(50)
    }
  }

  /**
   * Makes time pass by moving every stored time into the past. Triggers are off
   * so that append-only tables can move too.
   */
  async advance(minutes: number): Promise<void> {
    await this.settle()
    const tables = await this.db.query<{ name: string; columns: string[] }>(
      `SELECT format('%I', table_name) AS name,
              array_agg(format('%I', column_name)::text) AS columns
       FROM information_schema.columns
       WHERE table_schema = 'public'
         AND data_type = 'timestamp with time zone'
         AND table_name NOT LIKE '\\_%'
       GROUP BY table_name`
    )
    const updates = tables.map(({ name, columns }) => {
      const moved = columns.map(
        (column) => `${column} = ${column} - interval '${minutes} minutes'`
      )
      return `UPDATE ${name} SET ${moved.join(", ")};`
    })
    await this.db.query(
      `BEGIN; SET LOCAL session_replication_role = replica;
       ${updates.join("\n")} COMMIT;`
    )
  }

  /** Keeps everyone signed in after a long jump in time. */
  async renewSessions(): Promise<void> {
    await this.db.query(
      `UPDATE session SET expires_at = now() + interval '1 hour'
       WHERE revoked_at IS NULL`
    )
  }

  private dueEvents(): Promise<object[]> {
    return this.db.query(
      `SELECT event_type, state, last_error FROM outbox_event
       WHERE state NOT IN ('DISPATCHED', 'FAILED') AND available_at <= now()
         AND event_type NOT IN
           ('REFUND_APPROVAL_REQUIRED', 'PAID_ORDER_INVENTORY_EXCEPTION',
            'AGENT_RETAIL_PRICE_CLAMPED')`
    )
  }
}

/** Starts a world for this file and stops it afterwards. */
export function useWorld(name: string): World {
  const world = new World(name)
  before(() => world.start(), { timeout: 60_000 })
  after(() => world.stop(), { timeout: 30_000 })
  return world
}

/** Last in every file: finds stale expected results and leaked secrets. */
export function testFinish(world: World): void {
  test("matches every expected result and keeps secrets out of the logs", () =>
    world.finish())
}

/**
 * A test for a problem listed in plans/005-rewrite-api-in-go.md. It must fail
 * on a target that still has the problem and pass on every other, so a fix
 * cannot go unnoticed.
 */
export function testKnownProblem(
  world: World,
  problem: number,
  name: string,
  body: () => Promise<void>
): void {
  const known = world.target.knownProblems.has(problem)
  test(`${name} [problem ${problem}${known ? ", expected failure" : ""}]`, async (context) => {
    if (!known) return body()
    try {
      await body()
    } catch (error) {
      if (!(error instanceof assert.AssertionError)) throw error
      const reason = error.message.replace(/\s+/g, " ").slice(0, 200)
      context.diagnostic(`Problem ${problem}, still broken: ${reason}`)
      return
    }
    assert.fail(
      `Problem ${problem} no longer happens. Remove it from knownProblems.`
    )
  })
}

export function accepted(response: ApiResponse): ApiResponse {
  assert.ok(
    response.status < 300,
    `${response.route} returned ${response.status}: ${JSON.stringify(response.body)}`
  )
  return response
}

export function idempotent(key: string = randomUUID()) {
  return { "idempotency-key": key }
}

export function sleep(milliseconds: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, milliseconds))
}
