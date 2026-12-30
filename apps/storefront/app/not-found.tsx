import type { Metadata } from "next"
import Link from "next/link"

import { Button } from "@workspace/ui/components/button"

import { StoreMessage } from "@/components/store-message"

export const metadata: Metadata = {
  title: "Not found",
  robots: { index: false, follow: false },
}

export default function NotFoundPage() {
  return (
    <StoreMessage
      action={
        <Button render={<Link href="/" />} size="lg" variant="outline">
          Go to the start
        </Button>
      }
      title="There is nothing here"
    >
      The link may be old, or have a typing mistake.
    </StoreMessage>
  )
}
