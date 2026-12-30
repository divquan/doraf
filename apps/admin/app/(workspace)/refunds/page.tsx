import { redirect } from "next/navigation"
import { PageHeader } from "@/components/_workspace/page-header"
import {
  type AdminRefund,
  type OrderWithoutVouchers,
  RefundOperations,
} from "@/components/refund-operations"
import { apiJson, apiRequest } from "@/lib/internal-api"

export default async function RefundsPage() {
  const [refundsResponse, ordersResponse] = await Promise.all([
    apiRequest("/admin/refunds?all=true", {}, true),
    apiRequest("/admin/orders/fulfillment-exceptions", {}, true),
  ])

  if (refundsResponse.status === 401 || ordersResponse.status === 401) {
    redirect("/login")
  }
  if (refundsResponse.status === 403 || ordersResponse.status === 403) {
    redirect("/dashboard")
  }

  const refunds = (await apiJson(refundsResponse)) as AdminRefund[]
  const orders = (await apiJson(ordersResponse)) as OrderWithoutVouchers[]

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-8">
      <PageHeader
        title="Refunds"
        description="Return money to buyers who paid twice or whose paid order got no vouchers. Nothing is sent before an administrator approves it."
      />
      <RefundOperations orders={orders} refunds={refunds} />
    </div>
  )
}
