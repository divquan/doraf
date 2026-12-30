import * as React from "react"

import { cn } from "@workspace/ui/lib/utils"

/**
 * A sheet of paper on the canvas: white, one hairline, no shadow. `flush`
 * drops the padding for content that brings its own rows.
 */
function Card({
  className,
  flush = false,
  ...props
}: React.ComponentProps<"div"> & { flush?: boolean }) {
  return (
    <div
      className={cn(
        "flex min-w-0 flex-col rounded-lg border bg-card",
        flush ? "overflow-hidden" : "gap-6 p-4 sm:p-6",
        className
      )}
      data-slot="card"
      {...props}
    />
  )
}

/** Title, optional explanation, optional action, above a card or inside one. */
function SectionHeader({
  title,
  description,
  action,
  as: Heading = "h2",
  className,
}: {
  title: React.ReactNode
  description?: React.ReactNode
  action?: React.ReactNode
  as?: "h2" | "h3"
  className?: string
}) {
  return (
    <div
      className={cn(
        "flex flex-wrap items-center justify-between gap-x-6 gap-y-3",
        className
      )}
      data-slot="section-header"
    >
      <div className="flex min-w-0 flex-col gap-1">
        <Heading className="text-base">{title}</Heading>
        {description ? (
          <p className="max-w-2xl text-pretty text-muted-foreground">
            {description}
          </p>
        ) : null}
      </div>
      {action ? (
        <div className="flex flex-wrap items-center gap-2">{action}</div>
      ) : null}
    </div>
  )
}

/** One subject of a page: a heading on the canvas and what belongs to it. */
function Section({
  title,
  description,
  action,
  className,
  children,
  ...props
}: Omit<React.ComponentProps<"section">, "title"> & {
  title: React.ReactNode
  description?: React.ReactNode
  action?: React.ReactNode
}) {
  return (
    <section className={cn("flex flex-col gap-4", className)} {...props}>
      <SectionHeader action={action} description={description} title={title} />
      {children}
    </section>
  )
}

export { Card, Section, SectionHeader }
