import * as React from "react"
import { type IconSvgElement } from "@hugeicons/react"

import { Icon } from "@workspace/ui/components/icon"
import { cn } from "@workspace/ui/lib/utils"

/** What a list says when it has nothing: why, and what to do about it. */
function Empty({
  icon,
  title,
  children,
  action,
  className,
}: {
  icon?: IconSvgElement
  title: React.ReactNode
  children?: React.ReactNode
  action?: React.ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        "flex w-full flex-col items-center justify-center gap-4 px-6 py-12 text-center",
        className
      )}
      data-slot="empty"
    >
      {icon ? (
        <Icon className="text-muted-foreground" icon={icon} size="lg" />
      ) : null}
      <div className="flex max-w-sm flex-col gap-1">
        <p className="font-medium">{title}</p>
        {children ? (
          <div className="text-pretty text-muted-foreground">{children}</div>
        ) : null}
      </div>
      {action}
    </div>
  )
}

export { Empty }
