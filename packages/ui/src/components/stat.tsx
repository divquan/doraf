import * as React from "react"

import { cn } from "@workspace/ui/lib/utils"

const columns = {
  2: "sm:grid-cols-2",
  3: "sm:grid-cols-3",
  4: "sm:grid-cols-2 lg:grid-cols-4",
} as const

/**
 * Figures that are read together share one card and are divided by hairlines.
 * The grid draws the lines: one-pixel gaps over the border colour.
 */
function StatGroup({
  className,
  of,
  ...props
}: React.ComponentProps<"dl"> & { of: keyof typeof columns }) {
  return (
    <dl
      className={cn(
        "grid grid-cols-1 gap-px overflow-hidden rounded-lg border bg-border",
        columns[of],
        className
      )}
      data-slot="stat-group"
      {...props}
    />
  )
}

function Stat({
  label,
  value,
  note,
  tone,
  action,
}: {
  label: React.ReactNode
  value: React.ReactNode
  note?: React.ReactNode
  tone?: "warning" | "destructive"
  action?: React.ReactNode
}) {
  return (
    <div
      className="flex items-start justify-between gap-4 bg-card p-4 sm:p-6"
      data-slot="stat"
    >
      <div className="flex min-w-0 flex-col gap-1">
        <dt className="text-muted-foreground">{label}</dt>
        <dd
          className={cn(
            "text-xl font-semibold",
            tone === "warning" && "text-warning",
            tone === "destructive" && "text-destructive"
          )}
        >
          {value}
        </dd>
        {note ? <dd className="text-muted-foreground">{note}</dd> : null}
      </div>
      {action}
    </div>
  )
}

export { Stat, StatGroup }
