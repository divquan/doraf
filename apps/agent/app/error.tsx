"use client"

import { PageError } from "@workspace/ui/components/page-message"

export default function ErrorPage({
  error,
  unstable_retry,
}: {
  error: Error & { digest?: string }
  unstable_retry: () => void
}) {
  return <PageError error={error} retry={unstable_retry} standalone />
}
