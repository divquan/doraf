"use client"

import { useRouter } from "next/navigation"

import { Button } from "@workspace/ui/components/button"
import { send } from "@workspace/ui/lib/request"

import { ActionDialog, useDialog } from "@/components/action-dialog"
import { type Agent } from "@/lib/types"

/** Suspends an agent, or lets them sell again. */
export function AgentAccess({ agent }: { agent: Agent }) {
  const router = useRouter()
  // The dialog keeps the agent it opened with: the page behind it changes
  // while it closes.
  const { subject, open, show, close } = useDialog<Agent>()
  const suspending = subject?.status === "ACTIVE"

  return (
    <>
      <Button onClick={() => show(agent)} variant="outline">
        {agent.status === "ACTIVE" ? "Suspend" : "Restore"}
      </Button>
      {subject ? (
        <ActionDialog
          confirm={suspending ? "Suspend agent" : "Restore agent"}
          description={
            suspending
              ? "Their store stops selling right away, and they cannot be paid. They can still sign in and look at their records."
              : "Their store can sell again, and they can be paid."
          }
          destructive={suspending}
          onClose={close}
          onConfirm={async (reason) => {
            await send(`/api/agents/${subject.id}/status`, {
              body: { status: suspending ? "SUSPENDED" : "ACTIVE", reason },
            })
            close()
            router.refresh()
          }}
          open={open}
          reason={{ least: 5 }}
          title={
            suspending ? `Suspend ${subject.name}?` : `Restore ${subject.name}?`
          }
        />
      ) : null}
    </>
  )
}
