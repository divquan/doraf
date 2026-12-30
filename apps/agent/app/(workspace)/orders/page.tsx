import type { Metadata } from "next"

import { Page, PageHeader } from "@workspace/ui/components/page"

import { OrdersList } from "@/components/orders-list"
import { type AgentOrder, type Paged } from "@/lib/types"
import { pageNumber, read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Orders" }

export default async function OrdersPage({
  searchParams,
}: PageProps<"/orders">) {
  const page = pageNumber((await searchParams).page)
  const orders = await read<Paged<AgentOrder>>(
    `/agent-auth/orders?page=${page}`
  )

  return (
    <Page>
      <PageHeader title="Orders" />
      <OrdersList orders={orders.items} pagination={orders.pagination} />
    </Page>
  )
}
