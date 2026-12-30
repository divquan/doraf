import * as React from "react"

import { cn } from "@workspace/ui/lib/utils"

/** Rows of like things, divided by hairlines. Lives in a flush card. */
function List({ className, ...props }: React.ComponentProps<"ul">) {
  return (
    <ul
      className={cn("flex flex-col divide-y", className)}
      data-slot="list"
      {...props}
    />
  )
}

/**
 * One row: what it is on the left, what it comes to on the right. This is also
 * how a table reads on a phone.
 */
function ListRow({
  title,
  detail,
  value,
  aside,
  leading,
  children,
  className,
  ...props
}: Omit<React.ComponentProps<"li">, "title" | "value"> & {
  title: React.ReactNode
  detail?: React.ReactNode
  value?: React.ReactNode
  aside?: React.ReactNode
  leading?: React.ReactNode
}) {
  return (
    <li
      className={cn("flex flex-col gap-3 px-4 py-3 sm:px-6", className)}
      data-slot="list-row"
      {...props}
    >
      <div className="flex items-start gap-3">
        {leading}
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <div className="font-medium">{title}</div>
          {detail ? (
            <div className="text-muted-foreground">{detail}</div>
          ) : null}
        </div>
        {value || aside ? (
          <div className="flex shrink-0 flex-col items-end gap-1 text-right tabular-nums">
            {value ? <div className="font-medium">{value}</div> : null}
            {aside}
          </div>
        ) : null}
      </div>
      {children}
    </li>
  )
}

/** A label and its value on one line. For summaries and settings. */
function Detail({
  label,
  children,
  className,
}: {
  label: React.ReactNode
  children: React.ReactNode
  className?: string
}) {
  return (
    <div
      className={cn("flex items-center justify-between gap-4 py-3", className)}
      data-slot="detail"
    >
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 text-right font-medium">{children}</dd>
    </div>
  )
}

function DetailList({ className, ...props }: React.ComponentProps<"dl">) {
  return (
    <dl
      className={cn("-my-3 flex flex-col divide-y", className)}
      data-slot="detail-list"
      {...props}
    />
  )
}

export { Detail, DetailList, List, ListRow }
