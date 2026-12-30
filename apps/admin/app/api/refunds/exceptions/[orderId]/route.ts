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
  { params }: { params: Promise<{ orderId: string }> }
) {
  try {
    requireSameOrigin(request)
    const { orderId } = await params
    const body = (await request.json()) as { reason?: string }
    const response = await apiRequest(
      `/admin/orders/fulfillment-exceptions/${encodeURIComponent(orderId)}/refund-request`,
      {
        method: "POST",
        headers: { "x-request-id": randomUUID() },
        body: JSON.stringify({ reason: body.reason }),
      },
      true
    )
    return noStoreJson(await apiJson(response))
  } catch (error) {
    return routeError(error, "The refund could not be requested")
  }
}
