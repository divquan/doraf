import { WorkspaceShell } from "@/components/workspace-shell"
import { currentOperator } from "@/lib/workspace"

export default async function WorkspaceLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return (
    <WorkspaceShell operator={await currentOperator()}>
      {children}
    </WorkspaceShell>
  )
}
