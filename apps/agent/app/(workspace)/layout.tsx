import { WorkspaceShell } from "@/components/workspace-shell"
import { apiJson, apiRequest } from "@/lib/agent-api"
import { type Onboarding } from "@/lib/types"
import { currentAgent } from "@/lib/workspace"

export default async function WorkspaceLayout({
  children,
}: {
  children: React.ReactNode
}) {
  const [agent, response] = await Promise.all([
    currentAgent(),
    apiRequest("/agent-auth/onboarding", {}, true),
  ])
  // The portal works without the setup guide, so its failure stays silent.
  const onboarding = response.ok
    ? ((await apiJson(response)) as Onboarding)
    : null

  return (
    <WorkspaceShell agent={agent} onboarding={onboarding}>
      {children}
    </WorkspaceShell>
  )
}
