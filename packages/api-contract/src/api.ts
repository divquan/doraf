import { execFile } from "node:child_process"
import { createWriteStream, existsSync } from "node:fs"
import { fileURLToPath } from "node:url"
import { promisify } from "node:util"
import {
  CRYPTO_KEYS,
  HUBTEL,
  LOOPS,
  PAYSTACK_SECRET_KEY,
  RELYING_PARTY,
  STOREFRONT_URL,
} from "./keys.ts"
import {
  baseEnvironment,
  freePorts,
  launch,
  ready,
  stopProcess,
} from "./process.ts"
import type { ProviderRoutes } from "./providers.ts"

const run = promisify(execFile)
const binary = fileURLToPath(
  new URL("../../../apps/api/dist/dashchecker", import.meta.url)
)

const WEB_APP_SECRET = "contract-web-app-secret-0123456789"

/** The jobs that keep state correct when immediate processing was missed. */
export type JobName =
  | "outbox-repair"
  | "payment-initialization"
  | "payment-reconciliation"
  | "refund-reconciliation"
  | "withdrawal-reconciliation"
  | "invariant-audit"

export interface StartOptions {
  databaseUrl: string
  /** Where the fake Paystack, Hubtel, and Loops servers listen. */
  providers: ProviderRoutes
  /** The API writes its output here; it is scanned for leaked secrets. */
  logFile: string
}

export interface RunningApi {
  url: string
  runJob(name: JobName): Promise<void>
  bootstrapAdministrator(displayName: string): Promise<{
    userId: string
    enrollmentToken: string
  }>
  stop(): Promise<void>
}

/** Creates the schema and seed data in an empty database. */
export async function prepareDatabase(databaseUrl: string): Promise<void> {
  if (!existsSync(binary)) {
    throw new Error("Build the API first: pnpm --filter @dashchecker/api build")
  }
  const env = { ...baseEnvironment(), DATABASE_URL: databaseUrl }
  await run(binary, ["migrate"], { env })
  await run(binary, ["seed"], { env })
}

export async function startApi(options: StartOptions): Promise<RunningApi> {
  const [port] = await freePorts(1)
  const env = { ...environment(options), PORT: String(port) }
  const log = createWriteStream(options.logFile, { flags: "a" })
  const child = launch(binary, ["serve"], env, log)
  const url = `http://127.0.0.1:${port}`
  try {
    await ready(`${url}/health/live`, child, options.logFile)
  } catch (error) {
    await stopProcess(child)
    throw error
  }
  return {
    url,
    async runJob(name) {
      await run(binary, ["job", name], { env })
    },
    async bootstrapAdministrator(displayName) {
      // The database is all it needs, so that is all it gets.
      const { stdout } = await run(binary, ["bootstrap-admin", displayName], {
        env: { ...baseEnvironment(), DATABASE_URL: options.databaseUrl },
      })
      return JSON.parse(stdout) as { userId: string; enrollmentToken: string }
    },
    async stop() {
      await stopProcess(child)
      await new Promise((resolve) => log.end(resolve))
    },
  }
}

/** What a web app sends when a person at this address uses it. */
export function callerHeaders(ip: string): Record<string, string> {
  return {
    "x-dashchecker-caller-address": ip,
    "x-dashchecker-web-app-secret": WEB_APP_SECRET,
  }
}

function environment(options: StartOptions): Record<string, string> {
  return {
    ...baseEnvironment(),
    APP_ENV: "production",
    DATABASE_URL: options.databaseUrl,
    DASHCHECKER_CRYPTO_KEYS_JSON: JSON.stringify(CRYPTO_KEYS),
    DASHCHECKER_STOREFRONT_URL: STOREFRONT_URL,
    DASHCHECKER_WEB_APP_SECRET: WEB_APP_SECRET,
    PAYSTACK_MODE: "live",
    PAYSTACK_SECRET_KEY,
    PAYSTACK_GUEST_EMAIL_DOMAIN: "guests.contract.test",
    PAYSTACK_BASE_URL: options.providers.paystack,
    HUBTEL_CLIENT_ID: HUBTEL.clientId,
    HUBTEL_CLIENT_SECRET: HUBTEL.clientSecret,
    HUBTEL_SENDER_ID: HUBTEL.senderId,
    HUBTEL_BASE_URL: options.providers.hubtel,
    LOOPS_API_KEY: LOOPS.apiKey,
    LOOPS_VOUCHER_TRANSACTIONAL_ID: LOOPS.transactionalId,
    LOOPS_BASE_URL: options.providers.loops,
    INTERNAL_AUTH_RP_NAME: "Contract suite",
    INTERNAL_AUTH_RP_ID: RELYING_PARTY.id,
    INTERNAL_AUTH_ORIGIN: RELYING_PARTY.origin,
  }
}
