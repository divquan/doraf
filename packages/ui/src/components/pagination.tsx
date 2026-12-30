import Link from "next/link"
import { ArrowLeft01Icon, ArrowRight01Icon } from "@hugeicons/core-free-icons"

import { Button } from "@workspace/ui/components/button"
import { Icon } from "@workspace/ui/components/icon"

/** Hidden when there is only one page. */
function Pagination({
  page,
  totalPages,
  href,
}: {
  page: number
  totalPages: number
  href: (page: number) => string
}) {
  if (totalPages <= 1) return null
  const previous = page > 1
  const next = page < totalPages
  return (
    <nav
      aria-label="Pages"
      className="flex items-center justify-between gap-4 border-t px-4 py-3 sm:px-6"
    >
      <p className="text-muted-foreground tabular-nums">
        Page {page} of {totalPages}
      </p>
      <div className="flex gap-2">
        <Button
          disabled={!previous}
          render={previous ? <Link href={href(page - 1)} /> : undefined}
          size="sm"
          variant="outline"
        >
          <Icon icon={ArrowLeft01Icon} />
          Newer
        </Button>
        <Button
          disabled={!next}
          render={next ? <Link href={href(page + 1)} /> : undefined}
          size="sm"
          variant="outline"
        >
          Older
          <Icon icon={ArrowRight01Icon} />
        </Button>
      </div>
    </nav>
  )
}

export { Pagination }
