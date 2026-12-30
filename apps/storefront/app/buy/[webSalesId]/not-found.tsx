import type { Metadata } from "next"
import Link from "next/link"

import { Button } from "@workspace/ui/components/button"

import { StoreMessage } from "@/components/store-message"

export const metadata: Metadata = {
  title: "Store not found",
  robots: { index: false, follow: false },
}

// Unknown and suspended stores get the same answer on purpose, so the page says
// nothing about why the link failed (agents-and-sales-channels.md).
export default function StoreNotFound() {
  return (
    <StoreMessage
      action={
        <Button render={<Link href="/recover" />} size="lg" variant="outline">
          Already paid? See your codes
        </Button>
      }
      title="There is no store at this link"
    >
      Check the link for a typing mistake, or ask the seller to send it again.
    </StoreMessage>
  )
}
