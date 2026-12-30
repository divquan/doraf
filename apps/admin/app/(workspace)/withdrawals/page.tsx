import type { Metadata } from "next"

import { Page, PageHeader } from "@workspace/ui/components/page"

import { Withdrawals } from "@/components/withdrawals"
import { type Withdrawal } from "@/lib/types"
import { read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Withdrawals" }

export default async function WithdrawalsPage() {
  const withdrawals = await read<Withdrawal[]>("/admin/withdrawals")

  return (
    <Page>
      <PageHeader title="Withdrawals" />
      <Withdrawals withdrawals={withdrawals} />
    </Page>
  )
}
