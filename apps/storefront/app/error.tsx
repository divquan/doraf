"use client"

import { useEffect } from "react"

import { Button } from "@workspace/ui/components/button"

import { StoreMessage } from "@/components/store-message"

export default function ErrorPage({
  error,
  unstable_retry,
}: {
  error: Error & { digest?: string }
  unstable_retry: () => void
}) {
  useEffect(() => {
    console.error("Page did not load", {
      digest: error.digest,
      message: error.message,
    })
  }, [error])

  return (
    <StoreMessage
      action={
        <Button onClick={() => unstable_retry()} size="lg">
          Try again
        </Button>
      }
      title="This page did not load"
    >
      This is on our side and usually passes in a moment.
    </StoreMessage>
  )
}
