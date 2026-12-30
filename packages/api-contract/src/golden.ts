import assert from "node:assert/strict"
import { existsSync, readFileSync, writeFileSync } from "node:fs"
import { fileURLToPath } from "node:url"

const recording = process.env.CONTRACT_RECORD === "1"

/** Values that change on every run, and what replaces them. */
const VARYING: Array<[name: string, pattern: RegExp]> = [
  // Vouchers imported together are sold in no particular order.
  ["serial", /\bCONTRACT\d{6}\b/g],
  ["pin", /\b987654\d{6}\b/g],
  ["checkout-token", /^[\w-]{60,}\.[\w-]{43}$/g],
  ["uuid", /\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b/g],
  ["order", /\bDRF-[0-9a-f]{24}\b/g],
  ["payment", /\bDASHCHECKER-[0-9a-f]{36}\b/g],
  ["transfer", /\bdashchecker_wd_[0-9a-f]{32}\b/g],
  ["recipient", /\bRCP_\d+\b/g],
  ["transfer-code", /\bTRF_\w+\b/g],
  ["sales-id", /(?<![0-9a-f])[0-9a-f]{24}(?![0-9a-f])/g],
  ["token", /^[\w-]{43}$/g],
  // The WebAuthn user handle: 16 random bytes.
  ["handle", /^(?=.*[a-z])(?=.*[A-Z])[\w-]{22}$/g],
]
/** Exactly the format in use, so a different one shows up as a difference. */
const TIME = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$/

/**
 * Replaces varying values. The same value gets the same number, so a response
 * that mixes up two IDs still fails.
 */
export function normalize(value: unknown): unknown {
  const seen = new Map<string, string>()
  const counts = new Map<string, number>()
  const replace = (text: string): string => {
    if (TIME.test(text)) return "<time>"
    // The NestJS API says this in two ways.
    let result = text
      .replace("must match /\\S/ regular expression", "must not be blank")
      // It also passes on what its JSON parser said.
      .replace(
        /^Expected property name .* in JSON at .*$/,
        "The request body is not a valid JSON object"
      )
    for (const [name, pattern] of VARYING) {
      result = result.replace(pattern, (match) => {
        const known = seen.get(match)
        if (known) return known
        const next = (counts.get(name) ?? 0) + 1
        counts.set(name, next)
        seen.set(match, `<${name}:${next}>`)
        return `<${name}:${next}>`
      })
    }
    return result
  }
  const walk = (item: unknown): unknown => {
    if (typeof item === "string") return replace(item)
    if (Array.isArray(item)) return item.map(walk)
    if (item && typeof item === "object") {
      return Object.fromEntries(
        Object.entries(item).map(([key, child]) => [key, walk(child)])
      )
    }
    return item
  }
  return walk(value)
}

/** Expected results for one test file, kept in `expected/<name>.json`. */
export class Expected {
  private readonly file: string
  private readonly saved: Record<string, unknown>
  private readonly used = new Set<string>()

  constructor(name: string) {
    this.file = fileURLToPath(
      new URL(`../expected/${name}.json`, import.meta.url)
    )
    this.saved =
      !recording && existsSync(this.file)
        ? (JSON.parse(readFileSync(this.file, "utf8")) as typeof this.saved)
        : {}
  }

  /**
   * A response may forbid caching where the recorded one did not. When there is
   * nothing, NestJS sends an empty body and Go sends the JSON value null.
   */
  matchResponse(
    name: string,
    response: { headers: Record<string, string>; body: unknown }
  ): void {
    if (response.body === null) delete response.headers["content-type"]
    const saved = this.saved[name] as typeof response | undefined
    const { "cache-control": caching, ...headers } = response.headers
    const stricter =
      caching === "no-store" && saved && !saved.headers["cache-control"]
    this.match(name, stricter ? { ...response, headers } : response)
  }

  match(name: string, value: unknown): void {
    assert.ok(!this.used.has(name), `Expected result used twice: ${name}`)
    this.used.add(name)
    const actual = normalize(JSON.parse(JSON.stringify(value)))
    if (recording) {
      this.saved[name] = actual
      return
    }
    assert.ok(name in this.saved, `No expected result recorded for: ${name}`)
    assert.deepStrictEqual(actual, this.saved[name], name)
  }

  finish(): void {
    if (recording) {
      writeFileSync(this.file, `${JSON.stringify(this.saved, null, 2)}\n`)
      return
    }
    const unused = Object.keys(this.saved).filter(
      (name) => !this.used.has(name)
    )
    assert.deepEqual(unused, [], "Expected results no test checked")
  }
}
