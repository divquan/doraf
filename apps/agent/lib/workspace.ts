import "server-only"

import { cache } from "react"
import { redirect } from "next/navigation"

import { apiJson, apiRequest } from "@/lib/agent-api"
import { type Agent } from "@/lib/types"

/** The signed-in agent. Asked once per request, however many parts need it. */
export const currentAgent = cache(async (): Promise<Agent> => {
  const response = await apiRequest("/agent-auth/session", {}, true)
  if (response.status === 401) redirect("/login")
  return ((await apiJson(response)) as { agent: Agent }).agent
})

/** Reads something the page cannot do without. */
export async function read<T>(path: string): Promise<T> {
  const response = await apiRequest(path, {}, true)
  if (response.status === 401) redirect("/login")
  return (await apiJson(response)) as T
}

/** The page number in an address, or 1 for anything that is not one. */
export function pageNumber(value: string | string[] | undefined): number {
  const text = Array.isArray(value) ? value[0] : value
  if (!text || !/^[1-9]\d{0,4}$/.test(text)) return 1
  return Number(text)
}
