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
  { params }: { params: Promise<{ batchId: string }> }
) {
  try {
    requireSameOrigin(request)
    const { batchId } = await params
    const response = await apiRequest(
      `/admin/inventory/batches/${encodeURIComponent(batchId)}/removal`,
      { method: "POST", body: JSON.stringify(await request.json()) },
      true
    )
    return noStoreJson(await apiJson(response))
  } catch (error) {
    return routeError(error, "The batch could not be taken off sale")
  }
}
