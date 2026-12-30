import { CopyButton } from "@workspace/ui/components/copy-button"
import { cn } from "@workspace/ui/lib/utils"

/**
 * A checker as a slip of paper: what it is above the tear line, the two values
 * the buyer needs below it, large enough to type from.
 */
export function VoucherSlip({
  product,
  position,
  total,
  serialNumber,
  pin,
}: {
  product: string
  position: number
  total: number
  serialNumber: string
  pin: string
}) {
  return (
    <article className="overflow-hidden rounded-lg border bg-card">
      <header className="flex items-center justify-between gap-4 px-4 py-3 sm:px-6">
        <h3 className="text-sm">{product}</h3>
        {total > 1 ? (
          <span className="text-muted-foreground tabular-nums">
            {position} of {total}
          </span>
        ) : null}
      </header>
      <div className="mx-4 tear-line sm:mx-6" />
      <dl className="flex flex-col gap-3 px-4 py-3 sm:px-6 sm:py-4">
        <SlipValue label="Serial number" value={serialNumber} />
        <SlipValue label="PIN" strong value={pin} />
      </dl>
    </article>
  )
}

function SlipValue({
  label,
  value,
  strong = false,
}: {
  label: string
  value: string
  strong?: boolean
}) {
  return (
    <div className="flex items-center justify-between gap-3">
      <div className="min-w-0">
        <dt className="text-xs text-muted-foreground">{label}</dt>
        <dd
          className={cn(
            "font-mono text-lg break-all",
            strong ? "font-semibold" : "font-medium"
          )}
        >
          {value}
        </dd>
      </div>
      <CopyButton label={label.toLowerCase()} value={value} />
    </div>
  )
}
