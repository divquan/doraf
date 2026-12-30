import type { ReactNode } from "react"
import Link from "next/link"

import { Logo } from "@workspace/ui/components/brand"

/** A whole page with one thing to say: a store that is missing or failing. */
export function StoreMessage({
  title,
  children,
  action,
}: {
  title: string
  children: ReactNode
  action: ReactNode
}) {
  return (
    <main className="mx-auto flex min-h-svh w-full max-w-md flex-col items-start justify-center gap-6 px-4 py-12">
      <Link className="rounded-sm focus-ring" href="/">
        <Logo size="md" />
      </Link>
      <div className="flex flex-col gap-1">
        <h1 className="text-xl">{title}</h1>
        <p className="text-base text-pretty text-muted-foreground">
          {children}
        </p>
      </div>
      {action}
    </main>
  )
}
