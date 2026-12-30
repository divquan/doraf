import type { Metadata } from "next"

import { PageNotFound } from "@workspace/ui/components/page-message"

export const metadata: Metadata = { title: "Not found" }

export default function NotFoundPage() {
  return <PageNotFound standalone />
}
