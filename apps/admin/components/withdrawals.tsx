"use client"

import { type ReactNode, useState } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { MoneyReceiveCircleIcon } from "@hugeicons/core-free-icons"

import { Alert } from "@workspace/ui/components/alert"
import { Badge } from "@workspace/ui/components/badge"
import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Dialog, DialogPopup } from "@workspace/ui/components/dialog"
import { Empty } from "@workspace/ui/components/empty"
import { List, ListRow } from "@workspace/ui/components/list"
import { dateTime, money, networkName } from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"

import { useDialog } from "@/components/action-dialog"
import {
  type WithdrawalAction,
  WithdrawalForm,
} from "@/components/withdrawal-form"
import { withdrawalLabel } from "@/lib/labels"
import { type Withdrawal, type WithdrawalState } from "@/lib/types"

const settled: WithdrawalState[] = [
  "REJECTED",
  "CANCELLED",
  "SUCCESS",
  "FAILED",
  "REVERSED",
]
const yours: WithdrawalState[] = [
  "REQUESTED",
  "AWAITING_MANUAL_PAYMENT",
  "AWAITING_MERCHANT_OTP",
]
const AT_ONCE = 20

const time = (withdrawal: Withdrawal) => Date.parse(withdrawal.requestedAt)

export function Withdrawals({ withdrawals }: { withdrawals: Withdrawal[] }) {
  const router = useRouter()
  const dialog = useDialog<{
    withdrawal: Withdrawal
    action: WithdrawalAction
  }>()
  const [shown, setShown] = useState(AT_ONCE)
  const [checking, setChecking] = useState<string | null>(null)
  const [result, setResult] = useState<
    { text: string; failed: boolean } | undefined
  >()

  const waiting = withdrawals
    .filter((withdrawal) => yours.includes(withdrawal.state))
    .sort((a, b) => time(a) - time(b))
  const moving = withdrawals
    .filter(({ state }) => !yours.includes(state) && !settled.includes(state))
    .sort((a, b) => time(a) - time(b))
  const past = withdrawals
    .filter((withdrawal) => settled.includes(withdrawal.state))
    .sort((a, b) => time(b) - time(a))

  async function ask(withdrawal: Withdrawal) {
    setChecking(withdrawal.id)
    setResult(undefined)
    try {
      await send(`/api/withdrawals/${withdrawal.id}`, {
        body: { action: "verify" },
      })
      setResult({
        text: `Asked Paystack about ${withdrawal.agent.name}'s withdrawal. The status is up to date.`,
        failed: false,
      })
      router.refresh()
    } catch (cause) {
      setResult({ text: messageOf(cause), failed: true })
    } finally {
      setChecking(null)
    }
  }

  function open(withdrawal: Withdrawal, action: WithdrawalAction) {
    setResult(undefined)
    dialog.show({ withdrawal, action })
  }

  function actions(withdrawal: Withdrawal): ReactNode {
    const button = (
      label: string,
      action: WithdrawalAction,
      variant: "outline" | "ghost" = "outline",
      disabled = false
    ) => (
      <Button
        disabled={disabled}
        onClick={() => open(withdrawal, action)}
        size="sm"
        variant={variant}
      >
        {label}
      </Button>
    )
    const suspended = withdrawal.agent.status !== "ACTIVE"
    if (withdrawal.state === "REQUESTED")
      return (
        <>
          {button("Approve", "approve", "outline", suspended)}
          {button("Reject", "reject", "ghost")}
        </>
      )
    if (withdrawal.state === "AWAITING_MANUAL_PAYMENT")
      return (
        <>
          {button("Record payment", "mark-paid")}
          {button("Cancel", "cancel", "ghost")}
        </>
      )
    if (withdrawal.state === "AWAITING_MERCHANT_OTP")
      return button("Enter code", "finalize")
    if (!settled.includes(withdrawal.state) && withdrawal.transferStatus)
      return (
        <Button
          onClick={() => ask(withdrawal)}
          pending={checking === withdrawal.id}
          size="sm"
          variant="outline"
        >
          Check with Paystack
        </Button>
      )
    return null
  }

  function row(withdrawal: Withdrawal) {
    const { text, variant } = withdrawalLabel(withdrawal.state)
    const buttons = actions(withdrawal)
    const notes = [
      withdrawal.manualReference &&
        `Paid by hand${withdrawal.manualPaidByName ? ` by ${withdrawal.manualPaidByName}` : ""}, reference ${withdrawal.manualReference}`,
      withdrawal.decisionReason,
    ].filter(Boolean)
    return (
      <ListRow
        aside={<Badge variant={variant}>{text}</Badge>}
        detail={
          <>
            <p className="tabular-nums">{withdrawal.destinationMask}</p>
            <p className="tabular-nums">
              {withdrawal.network === "OTHER"
                ? null
                : `${networkName(withdrawal.network)}, `}
              {dateTime(withdrawal.requestedAt)}
            </p>
            {notes.map((note) => (
              <p className="text-pretty" key={note as string}>
                {note}
              </p>
            ))}
            {withdrawal.agent.status === "ACTIVE" ||
            settled.includes(withdrawal.state) ? null : (
              <p className="text-destructive">
                This agent is suspended and cannot be paid.
              </p>
            )}
          </>
        }
        key={withdrawal.id}
        title={
          <Link
            className="text-link focus-ring"
            href={`/agents/${withdrawal.agent.id}`}
          >
            {withdrawal.agent.name}
          </Link>
        }
        value={money(withdrawal.netAmountMinor)}
      >
        {buttons ? <div className="flex flex-wrap gap-2">{buttons}</div> : null}
      </ListRow>
    )
  }

  if (withdrawals.length === 0) {
    return (
      <Card flush>
        <Empty icon={MoneyReceiveCircleIcon} title="No withdrawals yet">
          When an agent asks for their earnings, you approve it here.
        </Empty>
      </Card>
    )
  }
  return (
    <>
      {result ? (
        <Alert variant={result.failed ? "destructive" : "success"}>
          {result.text}
        </Alert>
      ) : null}
      <Section title="Waiting for you">
        <Card flush>
          {waiting.length === 0 ? (
            <Empty title="Nothing to decide" />
          ) : (
            <List>{waiting.map(row)}</List>
          )}
        </Card>
      </Section>
      {moving.length > 0 ? (
        <Section title="On the way">
          <Card flush>
            <List>{moving.map(row)}</List>
          </Card>
        </Section>
      ) : null}
      {past.length > 0 ? (
        <Section title="Finished">
          <Card flush>
            <List>{past.slice(0, shown).map(row)}</List>
            {past.length > shown ? (
              <div className="border-t px-4 py-3 sm:px-6">
                <Button
                  onClick={() => setShown(shown + AT_ONCE)}
                  size="sm"
                  variant="outline"
                >
                  Show more
                </Button>
              </div>
            ) : null}
          </Card>
        </Section>
      ) : null}
      <Dialog
        onOpenChange={(next) => (next ? undefined : dialog.close())}
        open={dialog.open}
      >
        <DialogPopup>
          {dialog.subject ? (
            <WithdrawalForm
              {...dialog.subject}
              onDone={(text) => {
                setResult({ text, failed: false })
                dialog.close()
                router.refresh()
              }}
            />
          ) : null}
        </DialogPopup>
      </Dialog>
    </>
  )
}
