import * as React from "react"
import {
  Alert02Icon,
  CheckmarkCircle02Icon,
  InformationCircleIcon,
} from "@hugeicons/core-free-icons"
import { cva, type VariantProps } from "class-variance-authority"

import { Icon } from "@workspace/ui/components/icon"
import { cn } from "@workspace/ui/lib/utils"

const alertVariants = cva("flex w-full gap-3 rounded-md p-4 text-sm", {
  variants: {
    variant: {
      info: "bg-muted text-foreground",
      success: "bg-success-subtle text-success",
      warning: "bg-warning-subtle text-warning",
      destructive: "bg-destructive-subtle text-destructive",
    },
  },
  defaultVariants: { variant: "info" },
})

const alertIcons = {
  info: InformationCircleIcon,
  success: CheckmarkCircle02Icon,
  warning: Alert02Icon,
  destructive: Alert02Icon,
} as const

/**
 * A message that belongs to the page or the form above it. The icon and the
 * colour follow from the variant, so a screen cannot pair them differently.
 */
function Alert({
  className,
  variant,
  title,
  action,
  children,
  ...props
}: Omit<React.ComponentProps<"div">, "title"> &
  VariantProps<typeof alertVariants> & {
    title?: React.ReactNode
    action?: React.ReactNode
  }) {
  const kind = variant ?? "info"
  return (
    <div
      className={cn(alertVariants({ variant }), className)}
      data-slot="alert"
      role={kind === "destructive" ? "alert" : "status"}
      {...props}
    >
      <Icon icon={alertIcons[kind]} size="md" />
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        {title ? <p className="font-medium">{title}</p> : null}
        {children ? (
          <div className={cn("text-pretty", title && "text-foreground")}>
            {children}
          </div>
        ) : null}
        {action ? <div className="pt-2">{action}</div> : null}
      </div>
    </div>
  )
}

export { Alert }
