"use client"

import { useEffect } from "react"

import { Button } from "@workspace/ui/components/button"

import { StoreMessage } from "@/components/store-message"

// Anything but a missing store, such as the API being away for a moment.
export default function StoreError({
  error,
  unstable_retry,
}: {
  error: Error & { digest?: string }
  unstable_retry: () => void
}) {
  useEffect(() => {
    // Without the store's identifier, which can point to a person.
    console.error("Storefront resolution failed", {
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
      title="The store did not load"
    >
      This is on our side and usually passes in a moment.
    </StoreMessage>
  )
}
