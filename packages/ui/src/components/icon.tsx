import { HugeiconsIcon, type IconSvgElement } from "@hugeicons/react"

import { cn } from "@workspace/ui/lib/utils"

const sizes = {
  /** 16px. Beside 12px and 14px text, and inside controls. */
  sm: "size-4",
  /** 20px. Navigation, list rows and standalone icon buttons. */
  md: "size-5",
  /** 24px. Empty states and page-level messages. */
  lg: "size-6",
} as const

/**
 * Every icon in the product: Hugeicons, stroke-rounded, one stroke weight.
 * Colour is inherited from the text the icon belongs to.
 */
function Icon({
  icon,
  size = "sm",
  className,
  ...props
}: {
  icon: IconSvgElement
  size?: keyof typeof sizes
  className?: string
} & Omit<
  React.ComponentProps<typeof HugeiconsIcon>,
  "icon" | "size" | "strokeWidth" | "className"
>) {
  return (
    <HugeiconsIcon
      aria-hidden="true"
      className={cn("shrink-0", sizes[size], className)}
      icon={icon}
      strokeWidth={1.75}
      {...props}
    />
  )
}

export { Icon }
