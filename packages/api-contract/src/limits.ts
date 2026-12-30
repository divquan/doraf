import { callerHeaders } from "./api.ts"
import type { World } from "./world.ts"

export type Limited = [
  name: string,
  limit: number,
  method: string,
  path: string,
]

/** Calls until the answer is 429, and says how many were allowed. */
export async function allowed(
  world: World,
  [, expected, method, path]: Limited,
  ip: string
): Promise<number> {
  const headers = callerHeaders(ip)
  const body = method === "POST" ? {} : undefined
  for (let count = 0; count <= expected + 10; count += 1) {
    const response = await world.api.call(method, path, { body, headers })
    if (response.status === 429) {
      return count
    }
  }
  return Infinity
}
