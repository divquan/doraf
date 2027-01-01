"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"

import { Button } from "@workspace/ui/components/button"
import { count } from "@workspace/ui/lib/format"
import { send } from "@workspace/ui/lib/request"

import { ActionDialog, useDialog } from "@/components/action-dialog"
import { type AgentChoice, TestAgents } from "@/components/test-agents"

export interface BatchStock {
  id: string
  isTest: boolean
  testAgentIds: string[]
  available: number
  reserved: number
}

/** Keeps a batch for testing, and takes what is left of it off sale. */
export function BatchActions({
  batch,
  agents,
}: {
  batch: BatchStock
  agents: AgentChoice[]
}) {
  const router = useRouter()
  const testing = useDialog<BatchStock>()
  const removing = useDialog<BatchStock>()
  const [chosen, setChosen] = useState<string[]>([])

  async function act(id: string, action: string, body: object) {
    await send(`/api/inventory/batches/${id}/${action}`, { body })
    testing.close()
    removing.close()
    router.refresh()
  }

  const test = testing.subject
  const remove = removing.subject
  return (
    <>
      <Button
        onClick={() => {
          setChosen(batch.testAgentIds)
          testing.show(batch)
        }}
        variant="outline"
      >
        {batch.isTest ? "Change agents" : "Use for testing"}
      </Button>
      <Button onClick={() => removing.show(batch)} variant="outline">
        Take off sale
      </Button>

      {test ? (
        <ActionDialog
          confirm={test.isTest ? "Save agents" : "Use for testing"}
          description={
            test.isTest
              ? "Their stores sell only test vouchers of this checker until you take the batch off sale. Agents you remove go back to normal stock."
              : "Only the stores you choose can sell these vouchers, even while the checker is not on sale. They sell nothing else of this checker until you take the batch off sale. Their buyers pay as usual. A test batch can never become normal stock again."
          }
          onClose={testing.close}
          onConfirm={(reason) =>
            act(test.id, "test-agents", { agentIds: chosen, reason })
          }
          open={testing.open}
          ready={chosen.length > 0}
          reason={{ least: 5 }}
          title={
            test.isTest
              ? "Who can sell these test vouchers?"
              : "Use this batch for testing?"
          }
        >
          <TestAgents agents={agents} chosen={chosen} onChange={setChosen} />
        </ActionDialog>
      ) : null}

      {remove ? (
        <ActionDialog
          confirm="Take off sale"
          description={
            <>
              {remove.available > 0
                ? `${count(remove.available, "unsold voucher")} can never be sold again. `
                : "No unsold vouchers are left. "}
              {remove.reserved > 0
                ? `${count(remove.reserved, "voucher is", "vouchers are")} held for buyers who are paying now, and will be sold only if they pay. `
                : ""}
              {remove.isTest
                ? "The chosen stores go back to selling normal stock. "
                : ""}
              This cannot be undone.
            </>
          }
          destructive
          onClose={removing.close}
          onConfirm={(reason) => act(remove.id, "removal", { reason })}
          open={removing.open}
          reason={{ least: 5 }}
          title="Take this batch off sale?"
        />
      ) : null}
    </>
  )
}
