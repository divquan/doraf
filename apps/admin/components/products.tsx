"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"

import { Alert } from "@workspace/ui/components/alert"
import { Badge } from "@workspace/ui/components/badge"
import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import { List, ListRow } from "@workspace/ui/components/list"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@workspace/ui/components/table"
import { money } from "@workspace/ui/lib/format"
import { send } from "@workspace/ui/lib/request"

import { ActionDialog, useDialog } from "@/components/action-dialog"
import { adjusted, PriceDialog } from "@/components/price-dialog"
import { type PriceRange, type StockCounts } from "@/lib/types"

interface Product {
  id: string
  name: string
  status: "ACTIVE" | "UNAVAILABLE"
  counts: StockCounts
  price: PriceRange | null
}

/** Every state that holds vouchers, so that the numbers add up to the total. */
function stockNote(counts: StockCounts): string {
  const parts = [
    [counts.sold, "sold"],
    [counts.test, "for testing"],
    [counts.reserved, "reserved"],
    [counts.quarantined, "quarantined"],
    [counts.void, "off sale"],
    [counts.replaced, "replaced"],
    [counts.refunded, "refunded"],
  ] as const
  return parts
    .filter(([value, name]) => value > 0 || name === "sold")
    .map(([value, name]) => `${value.toLocaleString("en-US")} ${name}`)
    .join(", ")
}

export function Products({
  products,
  canEdit,
}: {
  products: Product[]
  canEdit: boolean
}) {
  const router = useRouter()
  const pricing = useDialog<Product>()
  const selling = useDialog<Product>()
  const [done, setDone] = useState<string | null>(null)

  async function toggle(product: Product, reason: string) {
    const stop = product.status === "ACTIVE"
    await send(`/api/products/${product.id}/status`, {
      body: { status: stop ? "UNAVAILABLE" : "ACTIVE", reason },
    })
    setDone(`${product.name} is ${stop ? "no longer" : "now"} on sale.`)
    selling.close()
    router.refresh()
  }

  const price = (product: Product) =>
    product.price ? (
      `${money(product.price.basePriceMinor)} to ${money(product.price.maximumRetailPriceMinor)}`
    ) : (
      <span className="text-muted-foreground">Not set</span>
    )
  const name = (product: Product) => (
    <span className="flex flex-wrap items-center gap-2">
      {product.name}
      {product.status === "ACTIVE" ? null : <Badge>Not on sale</Badge>}
    </span>
  )
  const inStock = (product: Product) =>
    product.counts.available === 0 ? (
      <span className="text-destructive">Sold out</span>
    ) : (
      product.counts.available.toLocaleString("en-US")
    )
  const actions = (product: Product) =>
    canEdit ? (
      <>
        <Button
          onClick={() => pricing.show(product)}
          size="sm"
          variant="outline"
        >
          {product.price ? "Change prices" : "Set prices"}
        </Button>
        <Button
          disabled={product.status !== "ACTIVE" && !product.price}
          onClick={() => selling.show(product)}
          size="sm"
          variant={product.status === "ACTIVE" ? "ghost" : "outline"}
        >
          {product.status === "ACTIVE" ? "Stop selling" : "Start selling"}
        </Button>
      </>
    ) : null

  const subject = selling.subject
  const stop = subject?.status === "ACTIVE"
  return (
    <>
      {done ? <Alert variant="success">{done}</Alert> : null}
      <Card flush>
        <div className="hidden lg:block">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Checker</TableHead>
                <TableHead numeric>In stock</TableHead>
                <TableHead>Used</TableHead>
                <TableHead>Prices</TableHead>
                {canEdit ? (
                  <TableHead>
                    <span className="sr-only">Actions</span>
                  </TableHead>
                ) : null}
              </TableRow>
            </TableHeader>
            <TableBody>
              {products.map((product) => (
                <TableRow className="align-middle" key={product.id}>
                  <TableCell className="font-medium">{name(product)}</TableCell>
                  <TableCell className="text-lg font-semibold" numeric>
                    {inStock(product)}
                  </TableCell>
                  <TableCell>
                    <span className="text-muted-foreground tabular-nums">
                      {stockNote(product.counts)}
                    </span>
                  </TableCell>
                  <TableCell className="whitespace-nowrap tabular-nums">
                    {price(product)}
                  </TableCell>
                  {canEdit ? (
                    <TableCell>
                      <div className="flex justify-end gap-2">
                        {actions(product)}
                      </div>
                    </TableCell>
                  ) : null}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        <List className="lg:hidden">
          {products.map((product) => (
            <ListRow
              aside={
                <span className="text-muted-foreground">
                  {product.counts.available === 0 ? "" : "in stock"}
                </span>
              }
              detail={
                <>
                  <p className="tabular-nums">{price(product)}</p>
                  <p className="tabular-nums">{stockNote(product.counts)}</p>
                </>
              }
              key={product.id}
              title={name(product)}
              value={
                <span className="text-lg font-semibold">
                  {inStock(product)}
                </span>
              }
            >
              {canEdit ? (
                <div className="flex flex-wrap gap-2">{actions(product)}</div>
              ) : null}
            </ListRow>
          ))}
        </List>
      </Card>

      {pricing.subject ? (
        <PriceDialog
          current={pricing.subject.price}
          description={`${pricing.subject.name}. Agents choose their own price between the two.`}
          onClose={pricing.close}
          onSave={async (change) => {
            const product = pricing.subject
            const saved = await send<{ clampedPriceCount?: number }>(
              "/api/pricing",
              { body: { productId: product?.id, ...change } }
            )
            setDone(
              `Prices saved for ${product?.name}. ${adjusted(saved.clampedPriceCount)}`
            )
            pricing.close()
            router.refresh()
          }}
          open={pricing.open}
          title={pricing.subject.price ? "Change prices" : "Set prices"}
        />
      ) : null}

      {subject ? (
        <ActionDialog
          confirm={stop ? "Stop selling" : "Start selling"}
          description={
            stop
              ? "Buyers can no longer order it, except test vouchers in the stores chosen for them. Orders already placed go on as usual."
              : "Buyers can order it in every store that offers it."
          }
          destructive={stop}
          onClose={selling.close}
          onConfirm={(reason) => toggle(subject, reason)}
          open={selling.open}
          reason={{ least: 5 }}
          title={
            stop ? `Stop selling ${subject.name}?` : `Sell ${subject.name}?`
          }
        />
      ) : null}
    </>
  )
}
