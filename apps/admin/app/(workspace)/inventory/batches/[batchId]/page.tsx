import type { Metadata } from "next"

import { Badge } from "@workspace/ui/components/badge"
import { Card, Section } from "@workspace/ui/components/card"
import { Detail, DetailList } from "@workspace/ui/components/list"
import { Page, PageHeader } from "@workspace/ui/components/page"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@workspace/ui/components/table"
import { count, dateOnly, dateTime, money } from "@workspace/ui/lib/format"

import { BackLink } from "@/components/back-link"
import { voucherLabel } from "@/lib/labels"
import { type BatchDetail } from "@/lib/types"
import { read } from "@/lib/workspace"

export const metadata: Metadata = { title: "Batch" }

/** "**********0065" becomes "•••• 0065": only the end tells vouchers apart. */
const mask = (value: string) => value.replace(/^\*+/, "•••• ")

export default async function BatchPage({
  params,
}: PageProps<"/inventory/batches/[batchId]">) {
  const { batchId } = await params
  const batch = await read<BatchDetail>(
    `/admin/inventory/batches/${encodeURIComponent(batchId)}`
  )

  return (
    <Page className="max-w-3xl">
      <PageHeader
        back={<BackLink href="/inventory">Inventory</BackLink>}
        description={`${count(batch.acceptedRowCount, "voucher")} from ${batch.vendorName}`}
        title={batch.product.name}
      />
      <Card>
        <DetailList>
          <Detail label="Reference">{batch.vendorReference}</Detail>
          <Detail label="Bought on">{dateOnly(batch.acquisitionDate)}</Detail>
          <Detail label="Cost each">
            {money(batch.unitAcquisitionCostMinor)}
          </Detail>
          <Detail label="Added">
            {dateTime(batch.importedAt)} by{" "}
            {batch.uploader?.displayName ?? "a former operator"}
          </Detail>
          {batch.sourceRowCount === batch.acceptedRowCount ? null : (
            <Detail label="Entered">
              {count(batch.sourceRowCount, "voucher")}
            </Detail>
          )}
        </DetailList>
      </Card>
      <Section title="Vouchers">
        <Card flush>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Serial number</TableHead>
                <TableHead>PIN</TableHead>
                <TableHead numeric>Status</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {batch.vouchers.map((voucher) => {
                const { text, variant } = voucherLabel(voucher)
                return (
                  <TableRow className="align-middle" key={voucher.id}>
                    <TableCell className="font-mono">
                      {mask(voucher.serialMask)}
                    </TableCell>
                    <TableCell className="font-mono">
                      {mask(voucher.pinMask)}
                    </TableCell>
                    <TableCell numeric>
                      <Badge variant={variant}>{text}</Badge>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </Card>
      </Section>
    </Page>
  )
}
