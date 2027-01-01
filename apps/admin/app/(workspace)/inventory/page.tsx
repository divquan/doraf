import type { Metadata } from "next"
import Link from "next/link"
import { BoxIcon } from "@hugeicons/core-free-icons"

import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Empty } from "@workspace/ui/components/empty"
import { List, ListRow } from "@workspace/ui/components/list"
import { Page, PageHeader } from "@workspace/ui/components/page"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@workspace/ui/components/table"
import { count, dateTime, money } from "@workspace/ui/lib/format"

import { BatchBadges } from "@/components/batch-badges"
import { Products } from "@/components/products"
import { type Batch, type Inventory, type Pricing } from "@/lib/types"
import { read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Inventory" }

export default async function InventoryPage() {
  const [pricing, inventory] = await Promise.all([
    read<Pricing>("/admin/products/pricing"),
    read<Inventory>("/admin/inventory"),
  ])
  const administrator = pricing.viewerRole === "ADMINISTRATOR"
  const prices = new Map(
    pricing.products.map((product) => [product.id, product.policy])
  )

  return (
    <Page>
      <PageHeader
        actions={
          administrator ? (
            <Button render={<Link href="/inventory/new" />}>
              Add vouchers
            </Button>
          ) : undefined
        }
        title="Inventory"
      />
      <Products
        canEdit={administrator}
        products={inventory.products.map((product) => ({
          ...product,
          price: prices.get(product.id) ?? null,
        }))}
      />
      <Section title="Batches">
        <Card flush>
          {inventory.batches.length === 0 ? (
            <Empty icon={BoxIcon} title="No vouchers added yet">
              Every batch you add is listed here, with its supplier and cost.
            </Empty>
          ) : (
            <Batches batches={inventory.batches} />
          )}
        </Card>
      </Section>
    </Page>
  )
}

function Batches({ batches }: { batches: Batch[] }) {
  const link = (batch: Batch) => (
    <span className="flex flex-wrap items-center gap-2">
      <Link
        className="text-link font-medium focus-ring"
        href={`/inventory/batches/${batch.id}`}
      >
        {batch.product.name}
      </Link>
      <BatchBadges batch={batch} />
    </span>
  )
  const by = (batch: Batch) => batch.uploader?.displayName ?? "Former operator"
  return (
    <>
      <div className="hidden md:block">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Checker</TableHead>
              <TableHead>Supplier</TableHead>
              <TableHead>Added by</TableHead>
              <TableHead numeric>Vouchers</TableHead>
              <TableHead numeric>Cost each</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {batches.map((batch) => (
              <TableRow key={batch.id}>
                <TableCell>
                  {link(batch)}
                  <p className="text-muted-foreground tabular-nums">
                    {dateTime(batch.importedAt)}
                  </p>
                </TableCell>
                <TableCell>
                  <p>{batch.vendorName}</p>
                  <p className="text-muted-foreground">
                    {batch.vendorReference}
                  </p>
                </TableCell>
                <TableCell>{by(batch)}</TableCell>
                <TableCell numeric>
                  {batch.acceptedRowCount.toLocaleString("en-US")}
                </TableCell>
                <TableCell numeric>
                  {money(batch.unitAcquisitionCostMinor)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <List className="md:hidden">
        {batches.map((batch) => (
          <ListRow
            aside={
              <span className="text-muted-foreground">
                {money(batch.unitAcquisitionCostMinor)} each
              </span>
            }
            detail={
              <>
                <p>
                  {batch.vendorName}, {batch.vendorReference}
                </p>
                <p className="tabular-nums">{dateTime(batch.importedAt)}</p>
                <p>{by(batch)}</p>
              </>
            }
            key={batch.id}
            title={link(batch)}
            value={count(batch.acceptedRowCount, "voucher")}
          />
        ))}
      </List>
    </>
  )
}
