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
import { BatchActions } from "@/components/batch-actions"
import { BatchBadges } from "@/components/batch-badges"
import { namesOf, voucherLabel } from "@/lib/labels"
import { type BatchDetail, type Pricing } from "@/lib/types"
import { currentOperator, read } from "@/lib/workspace"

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
  const inState = (state: string) =>
    batch.vouchers.filter(({ availability }) => availability === state).length
  const available = inState("AVAILABLE")
  const reserved = inState("RESERVED")
  // A test ends by taking its batch off sale, even when everything is sold.
  const canChange =
    !batch.removedAt &&
    (batch.isTest || available + reserved > 0) &&
    (await currentOperator()).role === "ADMINISTRATOR"
  const agents = canChange
    ? (await read<Pricing>("/admin/products/pricing")).agents
    : []

  return (
    <Page className="max-w-3xl">
      <PageHeader
        actions={
          canChange ? (
            <BatchActions
              agents={agents.map(({ id, name, phoneMask }) => ({
                id,
                name,
                phoneMask,
              }))}
              batch={{
                id: batch.id,
                isTest: batch.isTest,
                testAgentIds: batch.isTest
                  ? batch.testAgents.map(({ id }) => id)
                  : [],
                available,
                reserved,
              }}
            />
          ) : undefined
        }
        back={<BackLink href="/inventory">Inventory</BackLink>}
        badge={<BatchBadges batch={batch} />}
        description={`${count(batch.acceptedRowCount, "voucher")} from ${batch.vendorName}`}
        title={batch.product.name}
      />
      <Card>
        <DetailList>
          {batch.isTest ? (
            <Detail
              label={batch.removedAt ? "Was sold only by" : "Sold only by"}
            >
              {namesOf(batch.testAgents)}
            </Detail>
          ) : null}
          {batch.removedAt ? (
            <Detail label="Taken off sale">{dateTime(batch.removedAt)}</Detail>
          ) : null}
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
