import type { Metadata } from "next"

import { Card, Section } from "@workspace/ui/components/card"
import { Page, PageHeader } from "@workspace/ui/components/page"

import { PriceList } from "@/components/price-list"
import { StoreForm } from "@/components/store-form"
import { StoreLink } from "@/components/store-link"
import { qrDataUrl } from "@/lib/qr"
import { storeUrl } from "@/lib/storefront-url"
import { type PricingRow, type StoreSettings } from "@/lib/types"
import { currentAgent, read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Store" }

export default async function StorePage() {
  const [agent, settings, rows] = await Promise.all([
    currentAgent(),
    read<StoreSettings>("/agent-auth/sales-channel"),
    read<PricingRow[]>("/agent-auth/prices"),
  ])
  const readOnly = agent.status === "SUSPENDED"
  const url = storeUrl(
    settings.slug || settings.webSalesId,
    settings.subdomainUrl
  )

  return (
    <Page>
      <PageHeader title="Store" />
      <Section title="Link">
        <Card>
          <StoreLink qr={await qrDataUrl(url)} url={url} />
        </Card>
      </Section>
      <Section title="Prices">
        <PriceList readOnly={readOnly} rows={rows} />
      </Section>
      <Section title="Look">
        <StoreForm
          agentName={agent.name}
          readOnly={readOnly}
          rows={rows}
          settings={settings}
        />
      </Section>
    </Page>
  )
}
