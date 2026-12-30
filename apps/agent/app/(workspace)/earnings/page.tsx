import type { Metadata } from "next"

import { Earnings } from "@/components/earnings"
import {
  type Paged,
  type PayoutDestination,
  type WalletEntry,
  type WalletSummary,
  type Withdrawal,
} from "@/lib/types"
import { currentAgent, pageNumber, read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Earnings" }

export default async function EarningsPage({
  searchParams,
}: PageProps<"/earnings">) {
  const query = await searchParams
  const [agent, wallet, entries, withdrawals, destination] = await Promise.all([
    currentAgent(),
    read<WalletSummary>("/agent-wallet/summary"),
    read<Paged<WalletEntry>>(
      `/agent-wallet/transactions?page=${pageNumber(query.page)}`
    ),
    read<Withdrawal[]>("/agent-wallet/withdrawals"),
    read<PayoutDestination | null>("/agent-wallet/payout-destination"),
  ])

  return (
    <Earnings
      agent={agent}
      destination={destination?.network ? destination : null}
      entries={entries}
      openWithdraw={query.withdraw === "1"}
      wallet={wallet}
      withdrawals={withdrawals}
    />
  )
}
