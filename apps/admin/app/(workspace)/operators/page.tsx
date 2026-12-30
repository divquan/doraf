import type { Metadata } from "next"

import { Page, PageHeader } from "@workspace/ui/components/page"

import { InviteOperator } from "@/components/invite-operator"
import { requireAdministrator } from "@/lib/workspace"

export const metadata: Metadata = { title: "Operators" }

export default async function OperatorsPage() {
  await requireAdministrator()

  return (
    <Page className="max-w-2xl">
      <PageHeader
        description="Invite someone to work here. They set up their own passkey with a code that works once."
        title="Operators"
      />
      <InviteOperator />
    </Page>
  )
}
