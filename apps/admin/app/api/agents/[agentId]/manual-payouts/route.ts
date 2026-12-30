import { randomUUID } from "node:crypto"
import { NextRequest } from "next/server"
import {
  apiJson,
  apiRequest,
  noStoreJson,
  requireSameOrigin,
  routeError,
} from "@/lib/internal-api"

export async function POST(
  request: NextRequest,
  { params }: { params: Promise<{ agentId: string }> }
) {
  try {
    requireSameOrigin(request)
    const { agentId } = await params
    const body = (await request.json()) as {
      netAmountMinor?: string
      destination?: string
      reason?: string
    }
    const response = await apiRequest(
      `/admin/agents/${encodeURIComponent(agentId)}/manual-payouts`,
      {
        method: "POST",
        headers: { "x-request-id": randomUUID() },
        body: JSON.stringify({
          netAmountMinor: body.netAmountMinor,
          destination: body.destination,
          reason: body.reason,
        }),
      },
      true
    )
    return noStoreJson(await apiJson(response))
  } catch (error) {
    return routeError(error, "The payout could not be started")
  }
}
