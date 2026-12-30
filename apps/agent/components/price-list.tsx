"use client"

import { type FormEvent, useState } from "react"
import { useRouter } from "next/navigation"
import { Store01Icon } from "@hugeicons/core-free-icons"

import { Alert } from "@workspace/ui/components/alert"
import { Badge } from "@workspace/ui/components/badge"
import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import {
  Dialog,
  DialogBody,
  DialogClose,
  DialogFooter,
  DialogHeader,
  DialogPopup,
} from "@workspace/ui/components/dialog"
import { Empty } from "@workspace/ui/components/empty"
import { Detail, DetailList, List } from "@workspace/ui/components/list"
import { cedisText, money } from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"

import { PriceField, validPrice } from "@/components/price-field"
import { type PricingRow } from "@/lib/types"

/** What the store sells, for how much, and what each sale leaves the agent. */
export function PriceList({
  rows,
  readOnly,
}: {
  rows: PricingRow[]
  readOnly: boolean
}) {
  const [editing, setEditing] = useState<PricingRow | null>(null)
  const [open, setOpen] = useState(false)

  if (rows.length === 0) {
    return (
      <Card flush>
        <Empty icon={Store01Icon} title="Nothing to sell yet">
          We have not released any checkers. They appear here when we do.
        </Empty>
      </Card>
    )
  }
  return (
    <Card flush>
      <List>
        {rows.map((row) => {
          const price = row.pricing.retailPriceMinor
          return (
            <li
              className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 px-4 py-4 sm:px-6"
              key={row.product.id}
            >
              <div className="flex min-w-0 flex-1 basis-64 flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="text-sm">{row.product.name}</h3>
                  {row.product.status === "UNAVAILABLE" ? (
                    <Badge variant="warning">Out of stock</Badge>
                  ) : price === null ? (
                    <Badge variant="warning">Not for sale</Badge>
                  ) : null}
                </div>
                <p className="text-pretty text-muted-foreground">
                  {row.product.scopeDisclosure}
                </p>
              </div>
              <div className="flex flex-1 items-center justify-between gap-6 sm:flex-none">
                {price === null ? null : (
                  <div className="tabular-nums sm:text-right">
                    <p className="font-medium">{money(price)}</p>
                    <p className="text-muted-foreground">
                      You earn {money(row.pricing.profitMinor ?? 0)}
                    </p>
                  </div>
                )}
                {readOnly ? null : (
                  <Button
                    aria-label={
                      price === null
                        ? `Set the price of ${row.product.name}`
                        : `Change the price of ${row.product.name}`
                    }
                    onClick={() => {
                      setEditing(row)
                      setOpen(true)
                    }}
                    variant={price === null ? "default" : "outline"}
                  >
                    {price === null ? "Set price" : "Change"}
                  </Button>
                )}
              </div>
            </li>
          )
        })}
      </List>
      {editing ? (
        <PriceDialog
          key={`${editing.product.id}-${editing.pricing.retailPriceMinor}`}
          onOpenChange={setOpen}
          open={open}
          row={editing}
        />
      ) : null}
    </Card>
  )
}

function PriceDialog({
  row,
  open,
  onOpenChange,
}: {
  row: PricingRow
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const router = useRouter()
  const [value, setValue] = useState(cedisText(row.pricing.retailPriceMinor))
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const price = validPrice(row, value)

  async function save(event: FormEvent) {
    event.preventDefault()
    if (price === null) return
    setPending(true)
    setError(null)
    try {
      await send(`/api/agent-auth/prices/${row.product.id}`, {
        body: { retailPriceMinor: price },
        fallback: "The price could not be saved.",
      })
      onOpenChange(false)
      router.refresh()
    } catch (cause) {
      setError(messageOf(cause))
    } finally {
      setPending(false)
    }
  }

  return (
    <Dialog onOpenChange={onOpenChange} open={open}>
      <DialogPopup>
        <DialogHeader
          description="Buyers see the new price at once."
          title={row.product.name}
        />
        <form onSubmit={save}>
          <DialogBody>
            {error ? <Alert variant="destructive">{error}</Alert> : null}
            <PriceField
              autoFocus
              disabled={pending}
              label="Your price"
              onChange={setValue}
              row={row}
              value={value}
            />
            <DetailList className="my-0 border-t">
              <Detail label="Our price to you">
                {money(row.pricing.basePriceMinor)}
              </Detail>
              <Detail label="Highest price allowed">
                {money(row.pricing.maximumRetailPriceMinor)}
              </Detail>
            </DetailList>
          </DialogBody>
          <DialogFooter>
            <DialogClose
              render={
                <Button disabled={pending} type="button" variant="outline" />
              }
            >
              Cancel
            </DialogClose>
            <Button
              disabled={
                price === null || price === row.pricing.retailPriceMinor
              }
              pending={pending}
              type="submit"
            >
              Save price
            </Button>
          </DialogFooter>
        </form>
      </DialogPopup>
    </Dialog>
  )
}
