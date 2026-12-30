"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Field, FieldLabel } from "@workspace/ui/components/field"
import { List, ListRow } from "@workspace/ui/components/list"
import {
  NativeSelect,
  NativeSelectOption,
} from "@workspace/ui/components/native-select"
import { dateTime, money } from "@workspace/ui/lib/format"
import { send } from "@workspace/ui/lib/request"

import { ActionDialog, useDialog } from "@/components/action-dialog"
import { adjusted, PriceDialog } from "@/components/price-dialog"
import { type AgentPrice, type AgentPrices } from "@/lib/types"

/** Prices that hold for one agent only. */
export function AgentPriceList({
  agentId,
  agentName,
  prices,
}: {
  agentId: string
  agentName: string
  prices: AgentPrices
}) {
  const router = useRouter()
  const editor = useDialog<AgentPrice | "new">()
  const removal = useDialog<AgentPrice>()
  const [productId, setProductId] = useState("")
  const [done, setDone] = useState<string | null>(null)

  const priced = prices.products.filter((product) => product.policy)
  const free = priced.filter(
    (product) =>
      !prices.overrides.some((override) => override.productId === product.id)
  )
  const editing = editor.subject === "new" ? null : editor.subject
  const chosen = priced.find(
    (product) =>
      product.id === (editing?.productId ?? (productId || free[0]?.id))
  )

  /** What holds for the agent: their own value, or else the usual one. */
  function range(override: AgentPrice): string {
    const usual = priced.find((product) => product.id === override.productId)
    const base = override.basePriceMinor ?? usual?.policy?.basePriceMinor
    const highest =
      override.maximumRetailPriceMinor ?? usual?.policy?.maximumRetailPriceMinor
    return base === undefined || highest === undefined
      ? "Not on sale"
      : `${money(base)} to ${money(highest)}`
  }

  return (
    <Section
      action={
        free.length > 0 ? (
          <Button
            onClick={() => {
              setProductId("")
              editor.show("new")
            }}
            size="sm"
            variant="outline"
          >
            Add special price
          </Button>
        ) : undefined
      }
      description={
        prices.overrides.length === 0
          ? `${agentName} sells at the usual prices.`
          : undefined
      }
      title="Special prices"
    >
      {done ? <Alert variant="success">{done}</Alert> : null}
      {prices.overrides.length > 0 ? (
        <Card flush>
          <List>
            {prices.overrides.map((override) => (
              <ListRow
                detail={
                  <>
                    <p className="tabular-nums">
                      Since {dateTime(override.effectiveFrom)}
                    </p>
                    <p>{override.reason}</p>
                  </>
                }
                key={override.id}
                title={override.productName}
                value={range(override)}
              >
                <div className="flex flex-wrap gap-2">
                  <Button
                    onClick={() => editor.show(override)}
                    size="sm"
                    variant="outline"
                  >
                    Change
                  </Button>
                  <Button
                    onClick={() => removal.show(override)}
                    size="sm"
                    variant="ghost"
                  >
                    Remove
                  </Button>
                </div>
              </ListRow>
            ))}
          </List>
        </Card>
      ) : null}

      {editor.subject && chosen ? (
        <PriceDialog
          current={editing}
          description={
            editing
              ? `${editing.productName}, for ${agentName} only.`
              : `For ${agentName} only.`
          }
          onClose={editor.close}
          onSave={async (change) => {
            const saved = await send<{ clampedPriceCount?: number }>(
              "/api/pricing/overrides",
              { body: { agentId, productId: chosen.id, ...change } }
            )
            setDone(
              `Special price saved for ${chosen.name}. ${adjusted(saved.clampedPriceCount)}`
            )
            editor.close()
            router.refresh()
          }}
          open={editor.open}
          standard={chosen.policy}
          title={editing ? "Change special price" : "Add special price"}
        >
          {editing ? null : (
            <Field>
              <FieldLabel htmlFor="special-product">Checker</FieldLabel>
              <NativeSelect
                id="special-product"
                onChange={(event) => setProductId(event.target.value)}
                value={chosen.id}
              >
                {free.map((product) => (
                  <NativeSelectOption key={product.id} value={product.id}>
                    {product.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </Field>
          )}
        </PriceDialog>
      ) : null}

      {removal.subject ? (
        <ActionDialog
          confirm="Remove special price"
          description={`${agentName} goes back to the usual range for ${removal.subject.productName}. A price outside it moves to the nearest end.`}
          destructive
          onClose={removal.close}
          onConfirm={async (reason) => {
            const override = removal.subject
            const removed = await send<{ clampedPriceCount?: number }>(
              `/api/agents/${agentId}/pricing-overrides/${override?.id}/close`,
              { body: { reason } }
            )
            setDone(
              `Special price removed for ${override?.productName}. ${adjusted(removed.clampedPriceCount)}`
            )
            removal.close()
            router.refresh()
          }}
          open={removal.open}
          reason={{ least: 5 }}
          title="Remove this special price?"
        />
      ) : null}
    </Section>
  )
}
