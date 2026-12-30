import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@workspace/ui/components/field"
import { MoneyInput } from "@workspace/ui/components/input"
import { money, parseCedis } from "@workspace/ui/lib/format"

import { type PricingRow } from "@/lib/types"

/** The price in pesewas when it is within the agent's range, or null. */
export function validPrice(row: PricingRow, text: string): number | null {
  const minor = parseCedis(text)
  return minor !== null &&
    minor >= row.pricing.basePriceMinor &&
    minor <= row.pricing.maximumRetailPriceMinor
    ? minor
    : null
}

/** What buyers pay, and what that leaves the agent, while they type. */
export function PriceField({
  row,
  label,
  value,
  onChange,
  autoFocus,
  disabled,
}: {
  row: PricingRow
  label: string
  value: string
  onChange: (value: string) => void
  autoFocus?: boolean
  disabled?: boolean
}) {
  const id = `price-${row.product.id}`
  const price = validPrice(row, value)
  const range = `${money(row.pricing.basePriceMinor)} to ${money(row.pricing.maximumRetailPriceMinor)}`
  const wrong = value.trim() !== "" && price === null

  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <MoneyInput
        aria-describedby={`${id}-help`}
        aria-invalid={wrong}
        autoFocus={autoFocus}
        disabled={disabled}
        id={id}
        onChange={(event) => onChange(event.target.value)}
        value={value}
      />
      {wrong ? (
        <FieldError id={`${id}-help`}>Choose a price from {range}.</FieldError>
      ) : (
        <FieldDescription id={`${id}-help`}>
          {price === null ? (
            <>From {range}.</>
          ) : (
            <>
              You earn{" "}
              <span className="font-medium text-foreground tabular-nums">
                {money(price - row.pricing.basePriceMinor)}
              </span>{" "}
              on each one.
            </>
          )}
        </FieldDescription>
      )}
    </Field>
  )
}
