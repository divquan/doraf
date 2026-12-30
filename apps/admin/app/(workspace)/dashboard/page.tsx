import type { Metadata } from "next"
import Link from "next/link"
import { ArrowRight01Icon } from "@hugeicons/core-free-icons"

import { Tick } from "@workspace/ui/components/brand"
import { Card, Section } from "@workspace/ui/components/card"
import { Icon } from "@workspace/ui/components/icon"
import {
  Detail,
  DetailList,
  List,
  ListRow,
} from "@workspace/ui/components/list"
import { Page, PageHeader } from "@workspace/ui/components/page"
import { Stat, StatGroup } from "@workspace/ui/components/stat"
import { count, money } from "@workspace/ui/lib/format"

import { SystemChecks } from "@/components/system-checks"
import { type Overview } from "@/lib/types"
import { currentOperator, read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Dashboard" }

interface Task {
  title: string
  detail: string
  href: string
}

/** What someone has to do now, most pressing first. */
function tasks({ financial, fulfillment, invariants }: Overview): Task[] {
  const found: Task[] = []
  const unfilled = invariants?.checks.find(
    (check) => check.code === "ORDER_FULFILLMENT_ALLOCATIONS"
  )
  if (unfilled && unfilled.anomalyCount > 0) {
    found.push({
      title: `${count(unfilled.anomalyCount, "paid order")} without vouchers`,
      detail: "The buyer is waiting for vouchers or their money back.",
      href: "/refunds",
    })
  }
  if (financial.pendingWithdrawalCount > 0) {
    found.push({
      title: `${count(financial.pendingWithdrawalCount, "withdrawal")} not paid yet`,
      detail: `${money(financial.pendingWithdrawalAmountMinor)} for agents`,
      href: "/withdrawals",
    })
  }
  const empty = fulfillment.productSales.filter(
    (product) => product.availableStock === 0
  )
  if (empty.length > 0) {
    found.push({
      title: `${empty.map((product) => product.productName).join(", ")} sold out`,
      detail: "Buyers cannot order until vouchers are added.",
      href: "/inventory",
    })
  }
  return found
}

export default async function DashboardPage() {
  const [operator, overview] = await Promise.all([
    currentOperator(),
    read<Overview>("/admin/reporting/overview"),
  ])
  const { financial, fulfillment, operations, invariants } = overview
  const administrator = operator.role === "ADMINISTRATOR"
  const waiting = tasks(overview)
  const deliveries = fulfillment.deliveriesCount

  return (
    <Page>
      <PageHeader title="Dashboard" />

      <Section title="To do">
        <Card flush>
          {waiting.length === 0 ? (
            <p className="flex items-center gap-2 px-4 py-4 sm:px-6">
              <Tick />
              Nothing is waiting for you.
            </p>
          ) : (
            <List>
              {waiting.map((task) => {
                const row = (
                  <ListRow
                    aside={
                      administrator || task.href === "/inventory" ? (
                        <Icon
                          className="text-muted-foreground"
                          icon={ArrowRight01Icon}
                          size="md"
                        />
                      ) : undefined
                    }
                    className="relative transition-colors has-[a]:hover:bg-accent"
                    detail={task.detail}
                    key={task.title}
                    title={
                      administrator || task.href === "/inventory" ? (
                        <Link
                          className="rounded-sm focus-ring after:absolute after:inset-0"
                          href={task.href}
                        >
                          {task.title}
                        </Link>
                      ) : (
                        task.title
                      )
                    }
                  />
                )
                return row
              })}
            </List>
          )}
        </Card>
      </Section>

      <Section title="Money">
        <StatGroup of={4}>
          <Stat
            label="Sales"
            note={count(fulfillment.paidOrders, "paid order")}
            value={money(financial.totalGrossSalesMinor)}
          />
          <Stat
            label="Earned by agents"
            value={money(financial.totalAgentCommissionsMinor)}
          />
          <Stat
            label="Kept by Dashchecker"
            value={money(financial.totalPlatformNetMinor)}
          />
          <Stat
            label="Owed to agents"
            note={
              BigInt(financial.totalActiveHoldsMinor) > 0n
                ? `${money(financial.totalActiveHoldsMinor)} set aside`
                : undefined
            }
            value={money(financial.totalActiveWalletBalancesMinor)}
          />
        </StatGroup>
      </Section>

      <div className="grid gap-8 lg:grid-cols-2">
        <Section title="Checkers">
          <Card flush>
            <List>
              {fulfillment.productSales.map((product) => (
                <ListRow
                  detail={`${product.soldCount.toLocaleString("en-US")} sold`}
                  key={product.productCode}
                  title={product.productName}
                  value={
                    product.availableStock === 0 ? (
                      <span className="text-destructive">Sold out</span>
                    ) : (
                      `${product.availableStock.toLocaleString("en-US")} in stock`
                    )
                  }
                />
              ))}
            </List>
          </Card>
        </Section>
        <Section title="Activity">
          <Card>
            <DetailList>
              <Detail label="Orders">
                {fulfillment.totalOrders.toLocaleString("en-US")}
              </Detail>
              <Detail label="Not paid">
                {fulfillment.pendingOrders.toLocaleString("en-US")}
              </Detail>
              <Detail label="Voucher messages">
                {[
                  `${deliveries.delivered + deliveries.submitted} sent`,
                  deliveries.pending > 0 && `${deliveries.pending} waiting`,
                  deliveries.failed > 0 && `${deliveries.failed} failed`,
                ]
                  .filter(Boolean)
                  .join(", ")}
              </Detail>
              <Detail label="Agents">
                {[
                  `${operations.activeAgentCount} active`,
                  operations.suspendedAgentCount > 0 &&
                    `${operations.suspendedAgentCount} suspended`,
                ]
                  .filter(Boolean)
                  .join(", ")}
              </Detail>
            </DetailList>
          </Card>
        </Section>
      </div>

      {invariants ? <SystemChecks checks={invariants.checks} /> : null}
    </Page>
  )
}
