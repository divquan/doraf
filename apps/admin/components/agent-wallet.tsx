"use client"

import { useState } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import { Section } from "@workspace/ui/components/card"
import { Dialog, DialogPopup } from "@workspace/ui/components/dialog"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input, MoneyInput } from "@workspace/ui/components/input"
import { Stat, StatGroup } from "@workspace/ui/components/stat"
import { money, parseCedis } from "@workspace/ui/lib/format"
import { send } from "@workspace/ui/lib/request"

import { ActionForm } from "@/components/action-dialog"
import { type Wallet } from "@/lib/types"

// In pesewas: the fee and limits of docs/flows/agent-withdrawal.md.
const FEE = 100n
const LEAST = 1_000n
const MOST = 5_000_000n

/** An agent's balance, and a way to pay them without a request. */
export function AgentWallet({
  agentId,
  agentName,
  active,
  wallet,
}: {
  agentId: string
  agentName: string
  active: boolean
  wallet: Wallet
}) {
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [started, setStarted] = useState(false)
  const free = BigInt(wallet.withdrawableMinor) - FEE
  const most = free < MOST ? free : MOST
  const enough = most >= LEAST

  return (
    <Section
      action={
        <Button
          disabled={!active || !enough}
          onClick={() => setOpen(true)}
          size="sm"
          variant="outline"
        >
          Pay by hand
        </Button>
      }
      title="Earnings"
    >
      {started ? (
        <Alert
          action={
            <Button render={<Link href="/withdrawals" />} size="sm">
              Go to withdrawals
            </Button>
          }
          title="The money is set aside"
        >
          Pay {agentName} now, then record the payment under Withdrawals. You
          can cancel it there too.
        </Alert>
      ) : null}
      <StatGroup of={3}>
        <Stat
          label="Can be paid out"
          note={
            active
              ? enough
                ? undefined
                : `A payout is at least ${money(LEAST)}, plus ${money(FEE)} fee.`
              : "Not while suspended."
          }
          value={money(wallet.withdrawableMinor)}
        />
        <Stat label="Set aside" value={money(wallet.activeHoldsMinor)} />
        <Stat label="Balance" value={money(wallet.ledgerBalanceMinor)} />
      </StatGroup>
      <Dialog onOpenChange={setOpen} open={open}>
        <DialogPopup>
          <PayByHand
            agentName={agentName}
            most={most}
            onPay={async (payout) => {
              await send(`/api/agents/${agentId}/manual-payouts`, {
                body: payout,
              })
              setOpen(false)
              setStarted(true)
              router.refresh()
            }}
          />
        </DialogPopup>
      </Dialog>
    </Section>
  )
}

function PayByHand({
  agentName,
  most,
  onPay,
}: {
  agentName: string
  most: bigint
  onPay: (payout: {
    netAmountMinor: string
    destination: string
    reason: string
  }) => Promise<void>
}) {
  const [text, setText] = useState("")
  const [destination, setDestination] = useState("")
  const amount = parseCedis(text)
  const problem =
    text.trim() === ""
      ? null
      : amount === null
        ? "Enter an amount, like 25.00."
        : amount < LEAST
          ? `The smallest payout is ${money(LEAST)}.`
          : amount > most
            ? `This agent can be paid up to ${money(most)}.`
            : null

  return (
    <ActionForm
      confirm="Set money aside"
      description="This sends nothing. It sets the money aside, you pay the agent yourself, and then you record it under Withdrawals."
      onConfirm={(reason) =>
        onPay({
          netAmountMinor: String(amount),
          destination: destination.trim(),
          reason,
        })
      }
      ready={
        amount !== null && problem === null && destination.trim().length >= 3
      }
      reason={{ least: 3, label: "Reason, which the agent also sees" }}
      title={`Pay ${agentName} by hand`}
    >
      <Field>
        <FieldLabel htmlFor="payout-amount">Amount</FieldLabel>
        <MoneyInput
          aria-describedby="payout-amount-help"
          aria-invalid={problem !== null}
          id="payout-amount"
          onChange={(event) => setText(event.target.value)}
          value={text}
        />
        {problem ? (
          <FieldError id="payout-amount-help">{problem}</FieldError>
        ) : (
          <FieldDescription id="payout-amount-help">
            From {money(LEAST)} to {money(most)}. The usual {money(FEE)} fee
            comes on top.
          </FieldDescription>
        )}
      </Field>
      <Field>
        <FieldLabel htmlFor="payout-destination">How you pay</FieldLabel>
        <Input
          autoComplete="off"
          id="payout-destination"
          maxLength={120}
          onChange={(event) => setDestination(event.target.value)}
          placeholder="Cash at the office"
          value={destination}
        />
      </Field>
    </ActionForm>
  )
}
