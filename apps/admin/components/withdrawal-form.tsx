"use client"

import { type ReactNode, useState } from "react"

import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input, MoneyInput } from "@workspace/ui/components/input"
import { CodeInput } from "@workspace/ui/components/input-otp"
import { Detail, DetailList } from "@workspace/ui/components/list"
import { Segmented } from "@workspace/ui/components/toggle-group"
import { money, networkName, parseCedis } from "@workspace/ui/lib/format"
import { send } from "@workspace/ui/lib/request"

import { ActionForm } from "@/components/action-dialog"
import { type PayoutMethod, type Withdrawal } from "@/lib/types"

export type WithdrawalAction =
  | "approve"
  | "reject"
  | "finalize"
  | "mark-paid"
  | "cancel"

interface FormProps {
  withdrawal: Withdrawal
  onDone: (message: string) => void
}

/** The dialog for one decision about one withdrawal. */
export function WithdrawalForm({
  action,
  ...props
}: FormProps & { action: WithdrawalAction }) {
  if (action === "approve") return <Approve {...props} />
  if (action === "mark-paid") return <RecordPayment {...props} />
  if (action === "finalize") return <PaystackCode {...props} />
  return <Refuse {...props} action={action} />
}

function decide(withdrawal: Withdrawal, body: Record<string, unknown>) {
  return send(`/api/withdrawals/${withdrawal.id}`, { body })
}

function Summary({
  withdrawal,
  children,
}: {
  withdrawal: Withdrawal
  children?: ReactNode
}) {
  return (
    <DetailList className="my-0 border-b">
      <Detail label="Agent">{withdrawal.agent.name}</Detail>
      <Detail label="To">{withdrawal.destinationMask}</Detail>
      {withdrawal.network === "OTHER" ? null : (
        <Detail label="Network">{networkName(withdrawal.network)}</Detail>
      )}
      {children}
    </DetailList>
  )
}

function Approve({ withdrawal, onDone }: FormProps) {
  const [method, setMethod] = useState<PayoutMethod>("PAYSTACK")
  const amount = money(withdrawal.netAmountMinor)
  const name = withdrawal.agent.name

  return (
    <ActionForm
      confirm={method === "PAYSTACK" ? `Send ${amount}` : "Approve"}
      onConfirm={async (reason) => {
        await decide(withdrawal, {
          action: "approve",
          reason,
          payoutMethod: method,
        })
        onDone(
          method === "PAYSTACK"
            ? `Approved. Paystack is sending ${amount} to ${name}.`
            : `Approved. Pay ${name} ${amount}, then record the payment here.`
        )
      }}
      reason={{ least: 3 }}
      title={`Approve ${amount}?`}
    >
      <Summary withdrawal={withdrawal} />
      <Field>
        <p className="font-medium">How it is paid</p>
        <Segmented
          label="How it is paid"
          onChange={setMethod}
          options={[
            { value: "PAYSTACK", label: "Paystack" },
            { value: "MANUAL", label: "By hand" },
          ]}
          value={method}
        />
        <FieldDescription>
          {method === "PAYSTACK"
            ? "Paystack sends the money to the agent. It may ask you for a code first."
            : "You pay the agent yourself, then record the payment here. The money stays set aside until you do."}
        </FieldDescription>
      </Field>
    </ActionForm>
  )
}

function Refuse({
  withdrawal,
  action,
  onDone,
}: FormProps & { action: "reject" | "cancel" }) {
  const rejecting = action === "reject"
  const amount = money(withdrawal.netAmountMinor)
  return (
    <ActionForm
      confirm={rejecting ? "Reject withdrawal" : "Cancel payment"}
      description={`${amount} and the fee go back to ${withdrawal.agent.name}'s balance.${rejecting ? " They see your reason." : " Only do this if you have not paid."}`}
      destructive
      onConfirm={async (reason) => {
        await decide(withdrawal, { action, reason })
        onDone(
          `${rejecting ? "Rejected" : "Cancelled"}. ${amount} and the fee are back in ${withdrawal.agent.name}'s balance.`
        )
      }}
      reason={{ least: 3 }}
      title={rejecting ? "Reject this withdrawal?" : "Cancel this payment?"}
    />
  )
}

function RecordPayment({ withdrawal, onDone }: FormProps) {
  const [reference, setReference] = useState("")
  const [text, setText] = useState("")
  const amount = parseCedis(text)
  const right =
    amount !== null && BigInt(amount) === BigInt(withdrawal.netAmountMinor)
  const wrong = text.trim() !== "" && !right

  return (
    <ActionForm
      confirm="Record payment"
      description={`Only after you have paid ${withdrawal.agent.name}. This cannot be undone.`}
      onConfirm={async (reason) => {
        await decide(withdrawal, {
          action: "mark-paid",
          reference: reference.trim(),
          confirmedNetAmountMinor: String(amount),
          reason: reason || undefined,
        })
        onDone(`${money(withdrawal.netAmountMinor)} recorded as paid.`)
      }}
      ready={right && reference.trim().length >= 3}
      reason={{ least: 3, optional: true, label: "Note" }}
      title="Record a payment"
    >
      <Summary withdrawal={withdrawal}>
        <Detail label="Amount">{money(withdrawal.netAmountMinor)}</Detail>
      </Summary>
      <Field>
        <FieldLabel htmlFor="paid-amount">Amount you paid</FieldLabel>
        <MoneyInput
          aria-describedby="paid-amount-help"
          aria-invalid={wrong}
          id="paid-amount"
          onChange={(event) => setText(event.target.value)}
          value={text}
        />
        {wrong ? (
          <FieldError id="paid-amount-help">
            It must be exactly {money(withdrawal.netAmountMinor)}.
          </FieldError>
        ) : (
          <FieldDescription id="paid-amount-help">
            Type it again, as a check.
          </FieldDescription>
        )}
      </Field>
      <Field>
        <FieldLabel htmlFor="paid-reference">Reference</FieldLabel>
        <Input
          aria-describedby="paid-reference-help"
          autoComplete="off"
          id="paid-reference"
          onChange={(event) => setReference(event.target.value)}
          value={reference}
        />
        <FieldDescription id="paid-reference-help">
          The transaction or receipt number. The agent sees it.
        </FieldDescription>
      </Field>
    </ActionForm>
  )
}

function PaystackCode({ withdrawal, onDone }: FormProps) {
  const [code, setCode] = useState("")
  const amount = money(withdrawal.netAmountMinor)
  return (
    <ActionForm
      confirm={`Send ${amount}`}
      description={`Paystack sent your business a code to release ${amount} to ${withdrawal.agent.name}.`}
      onConfirm={async () => {
        await decide(withdrawal, { action: "finalize", otp: code })
        onDone(`Code accepted. Paystack is sending ${amount}.`)
      }}
      ready={code.length === 6}
      title="Enter the Paystack code"
    >
      <Field>
        <FieldLabel className="sr-only" htmlFor="paystack-code">
          Paystack code
        </FieldLabel>
        <CodeInput id="paystack-code" onChange={setCode} value={code} />
      </Field>
    </ActionForm>
  )
}
