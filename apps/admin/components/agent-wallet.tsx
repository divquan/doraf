"use client"

import { useState } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@workspace/ui/components/card"
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPopup,
  DialogTitle,
} from "@workspace/ui/components/dialog"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { Spinner } from "@workspace/ui/components/spinner"
import { readJson } from "@/lib/client-api"
import { formatMoney, ghsToPesewas } from "@/lib/format"

export interface AgentWalletBalance {
  ledgerBalanceMinor: string
  activeHoldsMinor: string
  withdrawableMinor: string
}

const FEE = 100n
const LEAST = 1_000n
const MOST = 5_000_000n

/** An agent's balance, and a way to pay them without a request. */
export function AgentWallet({
  agentId,
  isActive,
  wallet,
}: {
  agentId: string
  isActive: boolean
  wallet: AgentWalletBalance
}) {
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [amount, setAmount] = useState("")
  const [destination, setDestination] = useState("")
  const [reason, setReason] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [started, setStarted] = useState(false)

  const withdrawable = BigInt(wallet.withdrawableMinor)
  const most = withdrawable - FEE < MOST ? withdrawable - FEE : MOST
  const net = ghsToPesewas(amount)
  const amountFits = net !== null && net >= LEAST && net <= most
  const canPay = isActive && most >= LEAST

  async function start(event: React.FormEvent) {
    event.preventDefault()
    setPending(true)
    setError(null)
    try {
      await readJson(
        await fetch(`/api/agents/${agentId}/manual-payouts`, {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({
            netAmountMinor: net?.toString(),
            destination: destination.trim(),
            reason: reason.trim(),
          }),
        })
      )
      setOpen(false)
      setStarted(true)
      setAmount("")
      setDestination("")
      setReason("")
      router.refresh()
    } catch (cause) {
      setError(
        cause instanceof Error
          ? cause.message
          : "The payout could not be started"
      )
    } finally {
      setPending(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <CardTitle>Wallet</CardTitle>
            <CardDescription>
              Pay by hand when an agent cannot be paid through the normal
              withdrawal, for example in cash.
            </CardDescription>
          </div>
          <Button
            disabled={!canPay}
            onClick={() => {
              setError(null)
              setOpen(true)
            }}
            type="button"
            variant="outline"
          >
            Start manual payout
          </Button>
        </div>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {started ? (
          <Alert role="status">
            <AlertTitle>The money is set aside</AlertTitle>
            <AlertDescription>
              <p>
                Pay the agent now. Then confirm it under{" "}
                <Link className="underline" href="/withdrawals">
                  Withdrawals
                </Link>
                , or cancel it there to return the money to the wallet.
              </p>
            </AlertDescription>
          </Alert>
        ) : null}
        <dl className="grid gap-4 sm:grid-cols-3">
          <Amount label="Can be paid out" value={wallet.withdrawableMinor} />
          <Amount label="Set aside" value={wallet.activeHoldsMinor} />
          <Amount label="Balance" value={wallet.ledgerBalanceMinor} />
        </dl>
        {!isActive ? (
          <p className="text-xs text-muted-foreground">
            A suspended agent cannot be paid. Restore the agent first.
          </p>
        ) : !canPay ? (
          <p className="text-xs text-muted-foreground">
            A payout is at least {formatMoney(LEAST)}, plus a fee of{" "}
            {formatMoney(FEE)}.
          </p>
        ) : null}
      </CardContent>

      <Dialog
        onOpenChange={(next) => {
          if (!pending) setOpen(next)
        }}
        open={open}
      >
        <DialogPopup>
          <form className="flex flex-col gap-4" onSubmit={start}>
            <DialogHeader>
              <DialogTitle>Start a manual payout</DialogTitle>
              <DialogDescription>
                This sets the money aside. It sends nothing: you pay the agent
                yourself, and then confirm it under Withdrawals.
              </DialogDescription>
            </DialogHeader>
            {error ? (
              <Alert variant="destructive">
                <AlertTitle>Not started</AlertTitle>
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            ) : null}
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="payout-amount">
                  Amount the agent receives (GHS)
                </FieldLabel>
                <Input
                  id="payout-amount"
                  inputMode="decimal"
                  onChange={(event) => setAmount(event.target.value)}
                  value={amount}
                />
                <FieldDescription>
                  From {formatMoney(LEAST)} to {formatMoney(most)}. The wallet
                  is also charged the usual {formatMoney(FEE)} fee.
                </FieldDescription>
              </Field>
              <Field>
                <FieldLabel htmlFor="payout-destination">
                  How the agent is paid
                </FieldLabel>
                <Input
                  id="payout-destination"
                  maxLength={120}
                  minLength={3}
                  onChange={(event) => setDestination(event.target.value)}
                  placeholder="Cash at the office"
                  value={destination}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="payout-reason">Reason</FieldLabel>
                <Input
                  id="payout-reason"
                  maxLength={500}
                  minLength={3}
                  onChange={(event) => setReason(event.target.value)}
                  placeholder="Mobile Money account is blocked"
                  value={reason}
                />
                <FieldDescription>
                  Written to the audit history. The agent sees it too.
                </FieldDescription>
              </Field>
            </FieldGroup>
            <DialogFooter>
              <Button
                disabled={pending}
                onClick={() => setOpen(false)}
                type="button"
                variant="outline"
              >
                Cancel
              </Button>
              <Button
                disabled={
                  pending ||
                  !amountFits ||
                  destination.trim().length < 3 ||
                  reason.trim().length < 3
                }
                type="submit"
              >
                {pending ? <Spinner data-icon="inline-start" /> : null}
                Set money aside
              </Button>
            </DialogFooter>
          </form>
        </DialogPopup>
      </Dialog>
    </Card>
  )
}

function Amount({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="text-xl font-semibold tabular-nums">
        {formatMoney(value)}
      </dd>
    </div>
  )
}
