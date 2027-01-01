import * as React from "react"

import { cn } from "@workspace/ui/lib/utils"

/** One choice that is on or off, with its words. The whole row can be pressed. */
function Checkbox({
  className,
  children,
  detail,
  ...props
}: Omit<React.ComponentProps<"input">, "type"> & { detail?: React.ReactNode }) {
  return (
    <label
      className={cn("flex cursor-pointer items-start gap-3", className)}
      data-slot="checkbox"
    >
      <span className="flex h-5 shrink-0 items-center">
        <input
          className="size-4 cursor-pointer rounded-sm accent-mark focus-ring"
          type="checkbox"
          {...props}
        />
      </span>
      <span className="flex min-w-0 flex-col gap-1">
        <span className="font-medium">{children}</span>
        {detail ? (
          <span className="text-pretty text-muted-foreground">{detail}</span>
        ) : null}
      </span>
    </label>
  )
}

export { Checkbox }
