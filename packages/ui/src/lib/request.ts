/** Sends a change to this app's own API and answers with the result. */
export async function send<T = unknown>(
  path: string,
  options: { method?: "POST" | "PATCH"; body?: unknown; fallback?: string } = {}
): Promise<T> {
  const response = await fetch(path, {
    method: options.method ?? "POST",
    headers: { "content-type": "application/json" },
    ...(options.body === undefined
      ? {}
      : { body: JSON.stringify(options.body) }),
  })
  const body = (await response.json().catch(() => ({}))) as {
    message?: string | string[]
  }
  if (!response.ok) {
    const message = Array.isArray(body.message)
      ? body.message.join(". ")
      : body.message
    throw new Error(message || options.fallback || "That did not work.")
  }
  return body as T
}

export function messageOf(cause: unknown): string {
  return cause instanceof Error && cause.message
    ? cause.message
    : "Something went wrong. Try again."
}
