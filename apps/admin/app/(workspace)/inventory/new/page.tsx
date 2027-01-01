import type { Metadata } from "next"

import { Page, PageHeader } from "@workspace/ui/components/page"

import { AddVouchers } from "@/components/add-vouchers"
import { BackLink } from "@/components/back-link"
import { type Pricing } from "@/lib/types"
import { read, requireAdministrator } from "@/lib/workspace"

export const metadata: Metadata = { title: "Add vouchers" }

export default async function AddVouchersPage() {
  await requireAdministrator()
  const { products, agents } = await read<Pricing>("/admin/products/pricing")

  return (
    <Page className="max-w-2xl">
      <PageHeader
        back={<BackLink href="/inventory">Inventory</BackLink>}
        title="Add vouchers"
      />
      <AddVouchers
        agents={agents.map(({ id, name, phoneMask }) => ({
          id,
          name,
          phoneMask,
        }))}
        products={products.map(({ id, name }) => ({ id, name }))}
      />
    </Page>
  )
}
