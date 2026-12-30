import type { Metadata } from "next"

import { Page, PageHeader } from "@workspace/ui/components/page"

import { Refunds } from "@/components/refunds"
import { type Refund, type UnfilledOrder } from "@/lib/types"
import { read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Refunds" }

export default async function RefundsPage() {
  const [refunds, orders] = await Promise.all([
    read<Refund[]>("/admin/refunds?all=true"),
    read<UnfilledOrder[]>("/admin/orders/fulfillment-exceptions"),
  ])

  return (
    <Page>
      <PageHeader title="Refunds" />
      <Refunds orders={orders} refunds={refunds} />
    </Page>
  )
}
