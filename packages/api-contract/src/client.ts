import { randomUUID } from "node:crypto"
import { writeFileSync } from "node:fs"
import { join } from "node:path"
import { routeFor } from "./routes.ts"

export interface CallOptions {
  body?: unknown
  /** Sent exactly as given, for signed or malformed bodies. */
  rawBody?: string
  token?: string
  headers?: Record<string, string>
}

export interface ApiResponse {
  route: string
  status: number
  headers: Record<string, string>
  // Response shapes are what the suite checks, so they are not typed here.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  body: any
}

/** Headers that are part of the contract, when the API sends them. */
const RECORDED_HEADERS = ["cache-control", "content-type"]

export class ApiClient {
  private readonly covered = new Set<string>()
  private caller = 0

  constructor(
    private readonly baseUrl: string,
    private readonly callerHeaders: (ip: string) => Record<string, string>
  ) {}

  get(path: string, options?: CallOptions): Promise<ApiResponse> {
    return this.call("GET", path, options)
  }

  post(
    path: string,
    body?: unknown,
    options?: CallOptions
  ): Promise<ApiResponse> {
    return this.call("POST", path, { body, ...options })
  }

  patch(
    path: string,
    body?: unknown,
    options?: CallOptions
  ): Promise<ApiResponse> {
    return this.call("PATCH", path, { body, ...options })
  }

  /** Every call comes from a new address unless the options set one. */
  async call(
    method: string,
    path: string,
    options: CallOptions = {}
  ): Promise<ApiResponse> {
    this.caller += 1
    const ip = `10.${this.caller >> 16}.${(this.caller >> 8) & 255}.${this.caller & 255}`
    const body =
      options.rawBody ??
      (options.body === undefined ? undefined : JSON.stringify(options.body))
    const response = await fetch(this.baseUrl + path, {
      method,
      body,
      headers: {
        ...this.callerHeaders(ip),
        ...(body === undefined ? {} : { "content-type": "application/json" }),
        ...(options.token ? { authorization: `Bearer ${options.token}` } : {}),
        ...options.headers,
      },
    })
    const text = await response.text()
    return this.record(method, path, response, text)
  }

  /** Counts a call made elsewhere, such as to a separate task endpoint. */
  record(
    method: string,
    path: string,
    response: Response,
    text: string
  ): ApiResponse {
    const route = routeFor(method, path)
    this.covered.add(`${route} ${response.ok ? "accepted" : "refused"}`)
    return {
      route,
      status: response.status,
      headers: Object.fromEntries(
        RECORDED_HEADERS.flatMap((name) => {
          const value = response.headers.get(name)
          return value ? [[name, value]] : []
        })
      ),
      body: text ? parse(text) : null,
    }
  }

  saveCoverage(): void {
    const directory = process.env.CONTRACT_COVERAGE
    if (!directory) return
    writeFileSync(
      join(directory, `${randomUUID()}.json`),
      JSON.stringify([...this.covered])
    )
  }
}

function parse(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch {
    return text
  }
}
