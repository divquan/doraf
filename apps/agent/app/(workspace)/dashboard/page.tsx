import type { Metadata } from "next"
import Link from "next/link"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Page, PageHeader } from "@workspace/ui/components/page"
import { Stat, StatGroup } from "@workspace/ui/components/stat"
import { count, money } from "@workspace/ui/lib/format"

import { OrdersList } from "@/components/orders-list"
import { StoreLink } from "@/components/store-link"
import { qrDataUrl } from "@/lib/qr"
import { storeUrl } from "@/lib/storefront-url"
import {
  type AgentOrder,
  type Paged,
  type PricingRow,
  type SalesSummary,
  type SalesWindow,
  type StoreSettings,
  type WalletSummary,
} from "@/lib/types"
import { SMALLEST_DEBIT, withdrawalMinimum } from "@/lib/withdrawal"
import { currentAgent, read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Home" }

const sold = (window: SalesWindow) =>
  window.unitsSold === 0
    ? "No checkers sold"
    : `${count(window.unitsSold, "checker")} sold`

export default async function DashboardPage() {
  const [agent, rows, channel, wallet, sales, orders] = await Promise.all([
    currentAgent(),
    read<PricingRow[]>("/agent-auth/prices"),
    read<StoreSettings>("/agent-auth/sales-channel"),
    read<WalletSummary>("/agent-wallet/summary"),
    read<SalesSummary>("/agent-auth/sales-summary"),
    read<Paged<AgentOrder>>("/agent-auth/orders?page=1&limit=5"),
  ])
  const url = storeUrl(channel.slug || channel.webSalesId, channel.subdomainUrl)
  const qr = await qrDataUrl(url)
  const suspended = agent.status === "SUSPENDED"
  const canWithdraw =
    !suspended && BigInt(wallet.withdrawableMinor) >= SMALLEST_DEBIT
  const held = BigInt(wallet.activeHoldsMinor) > 0n
  const outOfStock = rows
    .filter((row) => row.product.status === "UNAVAILABLE")
    .map((row) => row.product.name)
  // With no price at all the store is not set up yet, which the shell says.
  const missing = rows.filter((row) => row.pricing.retailPriceMinor === null)
  const withoutPrice =
    suspended || missing.length === rows.length
      ? []
      : missing.map((row) => row.product.name)

  return (
    <Page>
      <PageHeader title={`Hello, ${agent.name.split(/\s+/)[0]}`} />

      {outOfStock.length > 0 || withoutPrice.length > 0 ? (
        <Alert
          action={
            withoutPrice.length > 0 ? (
              <Button render={<Link href="/my-store" />} variant="outline">
                Set prices
              </Button>
            ) : undefined
          }
          title="Not everything in your store is for sale"
          variant="warning"
        >
          {outOfStock.length > 0 ? (
            <p>Out of stock: {outOfStock.join(", ")}.</p>
          ) : null}
          {withoutPrice.length > 0 ? (
            <p>No price yet: {withoutPrice.join(", ")}.</p>
          ) : null}
        </Alert>
      ) : null}

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <div className="flex flex-col gap-1">
            <h2 className="text-sm font-normal text-muted-foreground">
              Ready to withdraw
            </h2>
            <p className="text-3xl font-semibold tabular-nums">
              {money(wallet.withdrawableMinor)}
            </p>
            {wallet.isNegative ? (
              <p className="text-destructive">
                Your balance is {money(wallet.ledgerBalanceMinor)}. New profit
                fills it first.
              </p>
            ) : held ? (
              <p className="text-muted-foreground">
                Another {money(wallet.activeHoldsMinor)} is on its way to you.
              </p>
            ) : !canWithdraw ? (
              <p className="text-muted-foreground">{withdrawalMinimum}</p>
            ) : null}
          </div>
          <Button
            className="mt-auto w-full sm:w-fit"
            render={
              <Link href={canWithdraw ? "/earnings?withdraw=1" : "/earnings"} />
            }
            variant={canWithdraw ? "default" : "outline"}
          >
            {canWithdraw ? "Withdraw" : "See your earnings"}
          </Button>
        </Card>
        <Card>
          <h2 className="text-sm font-normal text-muted-foreground">
            Your store
          </h2>
          <StoreLink qr={qr} url={url} />
        </Card>
      </div>

      <Section title="Your profit">
        <StatGroup of={3}>
          <Stat
            label="Today"
            note={sold(sales.today)}
            value={money(sales.today.profitMinor)}
          />
          <Stat
            label="This week"
            note={sold(sales.thisWeek)}
            value={money(sales.thisWeek.profitMinor)}
          />
          <Stat
            label="Since you started"
            note={sold(sales.total)}
            value={money(sales.total.profitMinor)}
          />
        </StatGroup>
      </Section>

      <Section
        action={
          orders.items.length > 0 ? (
            <Button render={<Link href="/orders" />} variant="link">
              See all
            </Button>
          ) : undefined
        }
        title="Latest orders"
      >
        <OrdersList orders={orders.items} />
      </Section>
    </Page>
  )
}
