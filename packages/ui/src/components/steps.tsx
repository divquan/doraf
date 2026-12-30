import { Tick } from "@workspace/ui/components/brand"
import { cn } from "@workspace/ui/lib/utils"

/** Where a person is in a short sequence. Finished steps carry the tick. */
function Steps({
  steps,
  current,
  className,
}: {
  steps: readonly string[]
  /** Zero-based. Equal to `steps.length` when everything is done. */
  current: number
  className?: string
}) {
  return (
    <ol
      className={cn("grid w-full auto-cols-fr grid-flow-col gap-2", className)}
    >
      {steps.map((step, index) => {
        const done = index < current
        const active = index === current
        return (
          <li
            aria-current={active ? "step" : undefined}
            className={cn(
              "flex min-w-0 items-center gap-1 border-t-2 pt-2 text-xs transition-colors",
              done || active
                ? "border-mark font-medium text-foreground"
                : "border-border text-muted-foreground"
            )}
            key={step}
          >
            {done ? <Tick /> : null}
            <span className="truncate">{step}</span>
            {done ? <span className="sr-only">, done</span> : null}
          </li>
        )
      })}
    </ol>
  )
}

export { Steps }
