import type { ReactNode } from "react"

import { PublicFooter } from "./public-footer"
import { PublicHeader } from "./public-header"

/** The frame of Dashchecker's own public pages. */
export function PublicPage({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-svh flex-col">
      <PublicHeader />
      <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-12 sm:px-8">
        {children}
      </main>
      <PublicFooter />
    </div>
  )
}

export function PublicTitle({
  title,
  children,
}: {
  title: string
  children?: ReactNode
}) {
  return (
    <header className="flex max-w-2xl flex-col gap-3">
      <h1 className="text-2xl">{title}</h1>
      {children ? (
        <div className="text-base text-pretty text-muted-foreground">
          {children}
        </div>
      ) : null}
    </header>
  )
}
