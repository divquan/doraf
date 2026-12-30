"use client"

import { useEffect } from "react"
import Link from "next/link"
import { Alert02Icon, Search01Icon } from "@hugeicons/core-free-icons"

import { Logo } from "@workspace/ui/components/brand"
import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import { Empty } from "@workspace/ui/components/empty"

/** Outside the workspace there is no navigation, so the logo says where. */
function Frame({
  standalone,
  children,
}: {
  standalone: boolean
  children: React.ReactNode
}) {
  if (!standalone) return <Card flush>{children}</Card>
  return (
    <main className="mx-auto flex min-h-svh w-full max-w-md flex-col gap-8 px-4 py-8 sm:justify-center">
      <Logo className="self-start" size="md" />
      <Card flush>{children}</Card>
    </main>
  )
}

/** For `error.tsx`: the page broke, or the API was away for a moment. */
function PageError({
  error,
  retry,
  standalone = false,
}: {
  error: Error & { digest?: string }
  retry: () => void
  standalone?: boolean
}) {
  useEffect(() => {
    console.error("Page did not load", {
      digest: error.digest,
      message: error.message,
    })
  }, [error])

  return (
    <Frame standalone={standalone}>
      <Empty
        action={<Button onClick={retry}>Try again</Button>}
        icon={Alert02Icon}
        title="This page did not load"
      >
        This is on our side and usually passes in a moment.
      </Empty>
    </Frame>
  )
}

/** For `not-found.tsx`. */
function PageNotFound({ standalone = false }: { standalone?: boolean }) {
  return (
    <Frame standalone={standalone}>
      <Empty
        action={
          <Button render={<Link href="/dashboard" />}>Go to the start</Button>
        }
        icon={Search01Icon}
        title="There is nothing here"
      >
        The link may be old, or have a typing mistake.
      </Empty>
    </Frame>
  )
}

export { PageError, PageNotFound }
