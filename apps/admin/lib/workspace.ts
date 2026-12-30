import "server-only"

import { cache } from "react"
import { notFound, redirect } from "next/navigation"

import { apiJson, apiRequest } from "@/lib/internal-api"
import { type Operator } from "@/lib/types"

/** The signed-in operator. Asked once per request, however many parts need it. */
export const currentOperator = cache(async (): Promise<Operator> => {
  const response = await apiRequest("/internal-auth/session", {}, true)
  if (response.status === 401) redirect("/login")
  return ((await apiJson(response)) as { operator: Operator }).operator
})

/**
 * Reads something the page cannot do without. Someone whose role may not see
 * it goes back to the dashboard.
 */
export async function read<T>(path: string): Promise<T> {
  const response = await apiRequest(path, {}, true)
  if (response.status === 401) redirect("/login")
  if (response.status === 403) redirect("/dashboard")
  if (response.status === 404) notFound()
  return (await apiJson(response)) as T
}

export async function requireAdministrator(): Promise<void> {
  if ((await currentOperator()).role !== "ADMINISTRATOR") redirect("/dashboard")
}

/** The page number in an address, or 1 for anything that is not one. */
export function pageNumber(value: string | string[] | undefined): number {
  const text = Array.isArray(value) ? value[0] : value
  if (!text || !/^[1-9]\d{0,4}$/.test(text)) return 1
  return Math.min(Number(text), 10_000)
}
