import { spawn } from "node:child_process"
import { mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { fileURLToPath } from "node:url"
import { createTemplate, removeLeftovers } from "./database.ts"
import { ROUTES } from "./routes.ts"
import { selectedTarget } from "./targets/index.ts"

/** How the NestJS API is built, and the switch away from it. */
const NEST_ONLY = ["interop.test.ts", "outbox-task.test.ts"]
/** What the NestJS API never had. */
const GO_ONLY = ["manual-payouts.test.ts"]

// Usage: run.ts [--record] [--only=<test name pattern>] [file name fragments...]
const args = process.argv.slice(2)
const record = args.includes("--record")
const only = args.find((arg) => arg.startsWith("--only="))?.slice(7)
const fragments = args.filter((arg) => !arg.startsWith("--"))

const testDirectory = fileURLToPath(new URL("../tests/", import.meta.url))
const target = selectedTarget()
const files = readdirSync(testDirectory)
  .filter((file) => file.endsWith(".test.ts"))
  .filter(
    (file) => !(target.name === "nest" ? GO_ONLY : NEST_ONLY).includes(file)
  )
  .filter(
    (file) =>
      fragments.length === 0 ||
      fragments.some((fragment) => file.includes(fragment))
  )
if (files.length === 0) throw new Error("No test files match")

const coverageDirectory = mkdtempSync(join(tmpdir(), "api-contract-"))
console.log(`Testing the ${target.name} API with ${files.length} files`)

await createTemplate((url) => target.prepareDatabase(url))
const code = await new Promise<number>((resolve) => {
  const child = spawn(
    process.execPath,
    [
      "--import",
      import.meta.resolve("tsx"),
      "--test",
      ...(only ? [`--test-name-pattern=${only}`] : []),
      `--test-concurrency=${process.env.CONTRACT_CONCURRENCY ?? 4}`,
      ...files.map((file) => join(testDirectory, file)),
    ],
    {
      stdio: "inherit",
      env: {
        ...process.env,
        CONTRACT_COVERAGE: coverageDirectory,
        ...(record ? { CONTRACT_RECORD: "1" } : {}),
      },
    }
  )
  child.once("exit", (exitCode) => resolve(exitCode ?? 1))
})
await removeLeftovers()

const complete = fragments.length === 0 && !only
const missing = complete ? missingCoverage() : []
rmSync(coverageDirectory, { recursive: true })
if (missing.length > 0) {
  console.error(`Routes not fully covered:\n  ${missing.join("\n  ")}`)
} else if (complete) {
  console.log("Every route is covered")
}
process.exitCode = code !== 0 || missing.length > 0 ? 1 : 0

function missingCoverage(): string[] {
  const seen = new Set(
    readdirSync(coverageDirectory).flatMap(
      (file) =>
        JSON.parse(
          readFileSync(join(coverageDirectory, file), "utf8")
        ) as string[]
    )
  )
  return ROUTES.filter(
    ({ nestOnly, goOnly }) => !(target.name === "nest" ? goOnly : nestOnly)
  ).flatMap(({ route, only, brokenBy }) =>
    ["accepted", "refused"]
      .filter((outcome) => !only || outcome === only)
      .filter(
        (outcome) =>
          outcome === "refused" ||
          !brokenBy ||
          !target.knownProblems.has(brokenBy)
      )
      .filter((outcome) => !seen.has(`${route} ${outcome}`))
      .map((outcome) => `${route} (${outcome})`)
  )
}
