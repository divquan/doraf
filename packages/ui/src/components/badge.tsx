import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"

import { cn } from "@workspace/ui/lib/utils"

const badgeVariants = cva(
  "inline-flex h-6 w-fit shrink-0 items-center rounded-sm px-2 text-xs font-medium whitespace-nowrap",
  {
    variants: {
      variant: {
        /** Settled, nothing to do. */
        neutral: "bg-muted text-muted-foreground",
        /** Finished well. */
        success: "bg-success-subtle text-success",
        /** Waiting for someone. */
        warning: "bg-warning-subtle text-warning",
        /** Went wrong. */
        destructive: "bg-destructive-subtle text-destructive",
      },
    },
    defaultVariants: { variant: "neutral" },
  }
)

type BadgeVariant = NonNullable<VariantProps<typeof badgeVariants>["variant"]>

/** The state of a thing, in one or two words, sentence case. Not a label. */
function Badge({
  className,
  variant,
  ...props
}: React.ComponentProps<"span"> & VariantProps<typeof badgeVariants>) {
  return (
    <span
      className={cn(badgeVariants({ variant }), className)}
      data-slot="badge"
      {...props}
    />
  )
}

export { Badge, type BadgeVariant }
