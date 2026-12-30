import { execFile, type ChildProcess } from "node:child_process"
import { createWriteStream, existsSync, type WriteStream } from "node:fs"
import { tmpdir } from "node:os"
import { fileURLToPath } from "node:url"
import { promisify } from "node:util"
import {
  CRYPTO_KEYS,
  HUBTEL,
  LOOPS,
  PAYSTACK_SECRET_KEY,
  RELYING_PARTY,
  STOREFRONT_URL,
} from "../keys.ts"
import type { RunningApi, StartOptions, Target } from "../target.ts"
import {
  baseEnvironment,
  freePorts,
  launch,
  ready,
  stopProcess,
} from "./process.ts"

const run = promisify(execFile)
const apiDirectory = fileURLToPath(
  new URL("../../../../apps/api/", import.meta.url)
)
const preload = fileURLToPath(new URL("./nest-preload.cjs", import.meta.url))
const tsx = import.meta.resolve("tsx")

const TASK_AUDIENCE = "https://tasks.contract.test/internal/tasks/outbox"
const TASK_TOKEN = "contract-task-token"

/** The NestJS API: an HTTP process, a task consumer, and one-shot jobs. */
export const nest: Target = {
  name: "nest",
  knownProblems: new Set([
    1, 2, 3, 4, 5, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17,
  ]),
  directCallerHeaders: (ip) => ({ "x-forwarded-for": ip }),
  webAppHeaders: () => ({}),

  async prepareDatabase(databaseUrl) {
    if (!existsSync(`${apiDirectory}dist/main.js`)) {
      throw new Error(
        "Build the API first: pnpm --filter @dashchecker/api build"
      )
    }
    const prisma = `${apiDirectory}node_modules/.bin/prisma`
    const env = {
      ...baseEnvironment(),
      DATABASE_URL: databaseUrl,
      DIRECT_URL: databaseUrl,
    }
    await run(prisma, ["migrate", "deploy"], { cwd: apiDirectory, env })
    await run(prisma, ["db", "seed"], { cwd: apiDirectory, env })
  },

  async start(options) {
    const [apiPort, taskPort] = await freePorts(2)
    const taskUrl = `http://127.0.0.1:${taskPort}/internal/tasks/outbox`
    const env = environment(options, taskUrl)
    const log = createWriteStream(options.logFile, { flags: "a" })
    const processes = [
      launchScript(["dist/main.js"], { ...env, PORT: String(apiPort) }, log),
      launchScript(
        ["dist/task-main.js"],
        { ...env, PORT: String(taskPort) },
        log
      ),
    ]
    const url = `http://127.0.0.1:${apiPort}`
    try {
      await Promise.all([
        ready(`${url}/health/live`, processes[0]!, options.logFile),
        ready(taskUrl, processes[1]!, options.logFile),
      ])
    } catch (error) {
      await Promise.all(processes.map(stopProcess))
      throw error
    }

    const api: RunningApi = {
      url,
      outboxTask: { url: taskUrl, audience: TASK_AUDIENCE, token: TASK_TOKEN },
      async runJob(name) {
        const job = launchScript(
          ["dist/job-main.js", name],
          { ...env, WORKER_ENABLED: "true", WORKER_EXECUTION: "run-once" },
          log
        )
        const code = await new Promise((resolve) => job.once("exit", resolve))
        if (code !== 0) throw new Error(`Job ${name} exited with ${code}`)
      },
      async bootstrapAdministrator(displayName) {
        const { stdout } = await run(
          process.execPath,
          [
            "--import",
            tsx,
            `${apiDirectory}scripts/bootstrap-internal-admin.ts`,
            displayName,
          ],
          { cwd: tmpdir(), env: { ...env, ...CRYPTO_KEYS } }
        )
        return JSON.parse(stdout) as {
          userId: string
          enrollmentToken: string
        }
      },
      async stop() {
        await Promise.all(processes.map(stopProcess))
        await new Promise((resolve) => log.end(resolve))
      },
    }
    return api
  },
}

function environment(options: StartOptions, taskUrl: string) {
  return {
    ...baseEnvironment(),
    NODE_ENV: "production",
    DATABASE_URL: options.databaseUrl,
    DASHCHECKER_CRYPTO_KEYS_JSON: JSON.stringify(CRYPTO_KEYS),
    DASHCHECKER_STOREFRONT_URL: STOREFRONT_URL,
    PAYSTACK_MODE: "live",
    PAYSTACK_SECRET_KEY,
    PAYSTACK_GUEST_EMAIL_DOMAIN: "guests.contract.test",
    HUBTEL_CLIENT_ID: HUBTEL.clientId,
    HUBTEL_CLIENT_SECRET: HUBTEL.clientSecret,
    HUBTEL_SENDER_ID: HUBTEL.senderId,
    HUBTEL_BASE_URL: HUBTEL.url,
    LOOPS_API_KEY: LOOPS.apiKey,
    LOOPS_VOUCHER_TRANSACTIONAL_ID: LOOPS.transactionalId,
    INTERNAL_AUTH_RP_NAME: "Contract suite",
    INTERNAL_AUTH_RP_ID: RELYING_PARTY.id,
    INTERNAL_AUTH_ORIGIN: RELYING_PARTY.origin,
    CLOUD_TASKS_PROJECT_ID: "contract",
    CLOUD_TASKS_LOCATION: "local",
    CLOUD_TASKS_QUEUE: "outbox",
    CLOUD_TASKS_TARGET_URL: TASK_AUDIENCE,
    CLOUD_TASKS_AUDIENCE: TASK_AUDIENCE,
    CLOUD_TASKS_SERVICE_ACCOUNT_EMAIL: "tasks@contract.iam.gserviceaccount.com",
    CONTRACT_TASK_URL: taskUrl,
    CONTRACT_TASK_TOKEN: TASK_TOKEN,
    CONTRACT_PROVIDER_ROUTES: JSON.stringify({
      "https://api.paystack.co": options.providers.paystack,
      [HUBTEL.url]: options.providers.hubtel,
      "https://app.loops.so/api/v1/transactional": options.providers.loops,
    }),
  }
}

/** Runs one of the API's entry points with the fake providers in place. */
function launchScript(
  args: string[],
  env: Record<string, string>,
  log: WriteStream
): ChildProcess {
  const [script, ...rest] = args
  return launch(
    process.execPath,
    ["--require", preload, `${apiDirectory}${script}`, ...rest],
    env,
    log
  )
}
