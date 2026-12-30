"use client"

import { type ReactNode, useState } from "react"

import { Dialog, DialogPopup } from "@workspace/ui/components/dialog"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input, MoneyInput } from "@workspace/ui/components/input"
import { Segmented } from "@workspace/ui/components/toggle-group"
import { cedisText, count, money, parseCedis } from "@workspace/ui/lib/format"

import { ActionForm } from "@/components/action-dialog"

export interface PriceChange {
  basePriceMinor?: number
  maximumRetailPriceMinor?: number
  effectiveFrom: string
  reason: string
}

/** What a new range did to the prices agents had chosen. */
export function adjusted(changed = 0): string {
  return changed === 0
    ? "No agent's price had to move."
    : `${count(changed, "agent price")} moved into the new range.`
}

interface PriceDialogProps {
  open: boolean
  onClose: () => void
  title: string
  description?: ReactNode
  current: {
    basePriceMinor: number | null
    maximumRetailPriceMinor: number | null
  } | null
  /** For one agent: the range that an empty field falls back to. */
  standard?: { basePriceMinor: number; maximumRetailPriceMinor: number } | null
  /** Fields above the prices, such as which checker. */
  children?: ReactNode
  onSave: (change: PriceChange) => Promise<void>
}

export function PriceDialog({ open, onClose, ...form }: PriceDialogProps) {
  return (
    <Dialog onOpenChange={(next) => (next ? undefined : onClose())} open={open}>
      <DialogPopup>
        <PriceForm {...form} />
      </DialogPopup>
    </Dialog>
  )
}

function PriceForm({
  title,
  description,
  current,
  standard,
  children,
  onSave,
}: Omit<PriceDialogProps, "open" | "onClose">) {
  const forAgent = standard !== undefined
  const [base, setBase] = useState(cedisText(current?.basePriceMinor ?? null))
  const [highest, setHighest] = useState(
    cedisText(current?.maximumRetailPriceMinor ?? null)
  )
  const [when, setWhen] = useState<"now" | "later">("now")
  const [date, setDate] = useState("")

  const baseMinor = parseCedis(base)
  const highestMinor = parseCedis(highest)
  const blank = (text: string) => text.trim() === ""
  const wrong = (text: string, value: number | null) =>
    !blank(text) && value === null
  const from = blank(base) ? standard?.basePriceMinor : baseMinor
  const to = blank(highest) ? standard?.maximumRetailPriceMinor : highestMinor
  const crossed =
    typeof from === "number" && typeof to === "number" && from > to
  const filled = forAgent
    ? !(blank(base) && blank(highest))
    : !blank(base) && !blank(highest)
  const ready =
    filled &&
    !wrong(base, baseMinor) &&
    !wrong(highest, highestMinor) &&
    !crossed &&
    (when === "now" || date !== "")

  return (
    <ActionForm
      confirm="Save prices"
      description={description}
      onConfirm={(reason) =>
        onSave({
          basePriceMinor: baseMinor ?? undefined,
          maximumRetailPriceMinor: highestMinor ?? undefined,
          effectiveFrom: (when === "now"
            ? new Date()
            : new Date(date)
          ).toISOString(),
          reason,
        })
      }
      ready={ready}
      reason={{ least: 5 }}
      title={title}
    >
      {children}
      <div className="grid gap-4 sm:grid-cols-2">
        <Field>
          <FieldLabel htmlFor="base-price" optional={forAgent}>
            Base price
          </FieldLabel>
          <MoneyInput
            aria-invalid={wrong(base, baseMinor) || crossed}
            id="base-price"
            onChange={(event) => setBase(event.target.value)}
            placeholder={standard ? cedisText(standard.basePriceMinor) : "0.00"}
            value={base}
          />
          <FieldDescription>What we keep per checker.</FieldDescription>
        </Field>
        <Field>
          <FieldLabel htmlFor="highest-price" optional={forAgent}>
            Highest price
          </FieldLabel>
          <MoneyInput
            aria-invalid={wrong(highest, highestMinor) || crossed}
            id="highest-price"
            onChange={(event) => setHighest(event.target.value)}
            placeholder={
              standard ? cedisText(standard.maximumRetailPriceMinor) : "0.00"
            }
            value={highest}
          />
          <FieldDescription>The most a buyer can pay.</FieldDescription>
        </Field>
      </div>
      {crossed ? (
        <FieldError>
          The highest price cannot be below the base price.
        </FieldError>
      ) : null}
      {forAgent && standard ? (
        <p className="text-pretty text-muted-foreground">
          Leave one empty to keep the usual price. The usual range is{" "}
          {money(standard.basePriceMinor)} to{" "}
          {money(standard.maximumRetailPriceMinor)}.
        </p>
      ) : null}
      <p className="text-pretty text-muted-foreground">
        A price an agent already chose moves into the new range by itself.
      </p>
      <Field>
        <p className="font-medium">Starts</p>
        <Segmented
          label="Starts"
          onChange={setWhen}
          options={[
            { value: "now", label: "Right away" },
            { value: "later", label: "Later" },
          ]}
          value={when}
        />
        {when === "later" ? (
          <Input
            aria-label="Start date and time"
            onChange={(event) => setDate(event.target.value)}
            type="datetime-local"
            value={date}
          />
        ) : null}
      </Field>
    </ActionForm>
  )
}
