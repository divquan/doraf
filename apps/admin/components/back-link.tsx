import Link from "next/link"
import { ArrowLeft01Icon } from "@hugeicons/core-free-icons"

import { Icon } from "@workspace/ui/components/icon"

/** The way up, named after the page it goes to. */
export function BackLink({
  href,
  children,
}: {
  href: string
  children: React.ReactNode
}) {
  return (
    <Link
      className="touch-target flex w-fit items-center gap-1 rounded-sm font-medium text-muted-foreground focus-ring transition-colors hover:text-foreground"
      href={href}
    >
      <Icon icon={ArrowLeft01Icon} />
      {children}
    </Link>
  )
}
