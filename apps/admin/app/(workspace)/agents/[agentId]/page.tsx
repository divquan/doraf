import type { Metadata } from "next"

import { Badge } from "@workspace/ui/components/badge"
import { Section } from "@workspace/ui/components/card"
import { Page, PageHeader } from "@workspace/ui/components/page"
import { Stat, StatGroup } from "@workspace/ui/components/stat"
import { count, dateOnly, money } from "@workspace/ui/lib/format"

import { AgentAccess } from "@/components/agent-access"
import { AgentPriceList } from "@/components/agent-price-list"
import { AgentWallet } from "@/components/agent-wallet"
import { BackLink } from "@/components/back-link"
import { OrdersList } from "@/components/orders-list"
import {
  type Agent,
  type AgentPrices,
  type Order,
  type Paged,
  type SalesPeriod,
  type SalesSummary,
  type Wallet,
} from "@/lib/types"
import { pageNumber, read, requireAdministrator } from "@/lib/workspace"

export const metadata: Metadata = { title: "Agent" }

function Period({ label, sales }: { label: string; sales: SalesPeriod }) {
  return (
    <Stat
      label={label}
      note={
        <>
          <span className="block">
            {count(sales.orderCount, "order")},{" "}
            {count(sales.unitsSold, "checker")}
          </span>
          <span className="block">
            {money(sales.agentProfitMinor)} to agent
          </span>
          <span className="block">{money(sales.platformProfitMinor)} kept</span>
        </>
      }
      value={money(sales.retailTotalMinor)}
    />
  )
}

export default async function AgentPage({
  params,
  searchParams,
}: PageProps<"/agents/[agentId]">) {
  await requireAdministrator()
  const { agentId } = await params
  const page = pageNumber((await searchParams).page)
  const path = `/admin/agents/${encodeURIComponent(agentId)}`
  const [agent, sales, orders, prices, wallet] = await Promise.all([
    read<Agent>(path),
    read<SalesSummary>(`${path}/summary`),
    read<Paged<Order>>(`${path}/orders?page=${page}`),
    read<AgentPrices>(`${path}/pricing-overrides`),
    read<Wallet>(`${path}/wallet`),
  ])

  return (
    <Page>
      <PageHeader
        actions={<AgentAccess agent={agent} />}
        back={<BackLink href="/agents">Agents</BackLink>}
        badge={
          agent.status === "ACTIVE" ? null : (
            <Badge variant="destructive">Suspended</Badge>
          )
        }
        description={
          <span className="tabular-nums">
            {agent.phoneMask}, since {dateOnly(agent.createdAt)}
          </span>
        }
        title={agent.name}
      />
      <Section title="Sales">
        <StatGroup of={3}>
          <Period label="Today" sales={sales.today} />
          <Period label="This week" sales={sales.thisWeek} />
          <Period label="All time" sales={sales.total} />
        </StatGroup>
      </Section>
      <AgentWallet
        active={agent.status === "ACTIVE"}
        agentId={agentId}
        agentName={agent.name}
        wallet={wallet}
      />
      <AgentPriceList
        agentId={agentId}
        agentName={agent.name}
        prices={prices}
      />
      <Section title="Orders">
        <OrdersList agentId={agentId} orders={orders} />
      </Section>
    </Page>
  )
}
