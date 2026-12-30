import * as React from "react"

import { cn } from "@workspace/ui/lib/utils"

/** The vertical rhythm of a workspace page. */
function Page({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      className={cn("flex w-full flex-col gap-8", className)}
      data-slot="page"
      {...props}
    />
  )
}

/**
 * The page title. A description only when the title does not already say it.
 * `back` sits above the title on pages one level down.
 */
function PageHeader({
  title,
  description,
  actions,
  back,
  badge,
}: {
  title: React.ReactNode
  description?: React.ReactNode
  actions?: React.ReactNode
  back?: React.ReactNode
  badge?: React.ReactNode
}) {
  return (
    <header className="flex flex-col gap-3">
      {back}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="text-xl">{title}</h1>
            {badge}
          </div>
          {description ? (
            <p className="max-w-2xl text-pretty text-muted-foreground">
              {description}
            </p>
          ) : null}
        </div>
        {actions ? (
          <div className="flex flex-wrap items-center gap-2">{actions}</div>
        ) : null}
      </div>
    </header>
  )
}

export { Page, PageHeader }
