import { Loading03Icon } from "@hugeicons/core-free-icons"

import { Icon } from "@workspace/ui/components/icon"
import { cn } from "@workspace/ui/lib/utils"

function Spinner({
  className,
  size = "sm",
}: {
  className?: string
  size?: "sm" | "md" | "lg"
}) {
  return (
    <Icon
      aria-hidden={undefined}
      aria-label="Loading"
      className={cn("animate-spin", className)}
      icon={Loading03Icon}
      role="status"
      size={size}
    />
  )
}

export { Spinner }
