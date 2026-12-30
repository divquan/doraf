import type { Metadata } from "next"

import { Page, PageHeader } from "@workspace/ui/components/page"

import { AgentsList } from "@/components/agents-list"
import { type Pricing } from "@/lib/types"
import { read, requireAdministrator } from "@/lib/workspace"

export const metadata: Metadata = { title: "Agents" }

export default async function AgentsPage() {
  await requireAdministrator()
  const { agents } = await read<Pricing>("/admin/products/pricing")

  return (
    <Page>
      <PageHeader title="Agents" />
      <AgentsList agents={agents} />
    </Page>
  )
}
