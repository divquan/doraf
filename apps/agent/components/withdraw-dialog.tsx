"use client"

import { type FormEvent, useState } from "react"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import {
  Dialog,
  DialogBody,
  DialogClose,
  DialogFooter,
  DialogHeader,
  DialogPopup,
} from "@workspace/ui/components/dialog"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@workspace/ui/components/field"
import { MoneyInput } from "@workspace/ui/components/input"
import { Detail, DetailList } from "@workspace/ui/components/list"
import {
  cedisText,
  money,
  networkName,
  parseCedis,
} from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"

import { CodeStep } from "@/components/code-step"
import { type PayoutDestination } from "@/lib/types"
import {
  LARGEST_WITHDRAWAL,
  SMALLEST_WITHDRAWAL,
  WITHDRAWAL_FEE,
} from "@/lib/withdrawal"

/** An amount, then a code by SMS, then the request. */
export function WithdrawDialog({
  destination,
  phoneMask,
  withdrawableMinor,
  open,
  onOpenChange,
  onRequested,
}: {
  destination: PayoutDestination
  phoneMask: string
  withdrawableMinor: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onRequested: () => void
}) {
  const available = BigInt(withdrawableMinor)
  const most =
    available - WITHDRAWAL_FEE > LARGEST_WITHDRAWAL
      ? LARGEST_WITHDRAWAL
      : available - WITHDRAWAL_FEE
  const [text, setText] = useState("")
  const [challengeId, setChallengeId] = useState<string | null>(null)
  const [code, setCode] = useState("")
  /** Proof of the code, kept so that a failed request can be sent again. */
  const [token, setToken] = useState<string | null>(null)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const parsed = parseCedis(text)
  const amount = parsed === null ? null : BigInt(parsed)
  const problem =
    text.trim() === ""
      ? null
      : amount === null
        ? "Enter an amount, like 25.00."
        : amount < SMALLEST_WITHDRAWAL
          ? `The smallest withdrawal is ${money(SMALLEST_WITHDRAWAL)}.`
          : amount > most
            ? `You can withdraw up to ${money(most)}.`
            : null
  const valid = amount !== null && problem === null

  function reset() {
    setChallengeId(null)
    setCode("")
    setToken(null)
    setError(null)
  }

  async function run(action: () => Promise<void>): Promise<boolean> {
    setPending(true)
    setError(null)
    try {
      await action()
      return true
    } catch (cause) {
      setError(messageOf(cause))
      return false
    } finally {
      setPending(false)
    }
  }

  async function requestCode() {
    const challenge = await send<{ challengeId: string }>("/api/payouts/otp")
    setChallengeId(challenge.challengeId)
    setCode("")
    setToken(null)
  }

  async function request() {
    if (amount === null) return
    let proof = token
    if (!proof) {
      const verified = await send<{ withdrawalToken: string }>(
        "/api/payouts/verify",
        { body: { challengeId, code } }
      )
      proof = verified.withdrawalToken
      setToken(proof)
    }
    await send("/api/payouts", {
      body: {
        netAmountMinor: amount.toString(),
        network: destination.network,
        withdrawalToken: proof,
      },
      fallback: "The request was not sent. Your balance has not changed.",
    })
    setText("")
    reset()
    onRequested()
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    if (!valid) return
    void run(challengeId ? request : requestCode)
  }

  return (
    <Dialog
      onOpenChange={(nowOpen) => {
        if (!nowOpen) reset()
        onOpenChange(nowOpen)
      }}
      open={open}
    >
      <DialogPopup>
        <DialogHeader
          description={
            challengeId
              ? undefined
              : `To ${destination.accountName}, ${networkName(destination.network)}`
          }
          title={
            challengeId && amount !== null
              ? `Withdraw ${money(amount)}`
              : "Withdraw"
          }
        />
        <form onSubmit={submit}>
          <DialogBody>
            {error ? <Alert variant="destructive">{error}</Alert> : null}
            {challengeId ? (
              <CodeStep
                disabled={pending || token !== null}
                id="withdraw-code"
                onChange={setCode}
                onResend={() => run(requestCode)}
                phoneMask={phoneMask}
                value={code}
              />
            ) : (
              <>
                <Field>
                  <div className="flex items-baseline justify-between gap-4">
                    <FieldLabel htmlFor="amount">Amount</FieldLabel>
                    <Button
                      onClick={() => setText(cedisText(Number(most)))}
                      type="button"
                      variant="link"
                    >
                      All of it
                    </Button>
                  </div>
                  <MoneyInput
                    aria-describedby="amount-help"
                    aria-invalid={problem !== null}
                    autoFocus
                    id="amount"
                    onChange={(event) => setText(event.target.value)}
                    value={text}
                  />
                  {problem ? (
                    <FieldError id="amount-help">{problem}</FieldError>
                  ) : (
                    <FieldDescription id="amount-help">
                      From {money(SMALLEST_WITHDRAWAL)} to {money(most)}.
                    </FieldDescription>
                  )}
                </Field>
                <DetailList className="my-0 border-t">
                  <Detail label="Fee">{money(WITHDRAWAL_FEE)}</Detail>
                  <Detail label="Taken from your balance">
                    {valid ? money(amount + WITHDRAWAL_FEE) : "–"}
                  </Detail>
                </DetailList>
              </>
            )}
          </DialogBody>
          <DialogFooter>
            {challengeId ? (
              <Button
                disabled={pending}
                onClick={reset}
                type="button"
                variant="outline"
              >
                Back
              </Button>
            ) : (
              <DialogClose
                render={
                  <Button disabled={pending} type="button" variant="outline" />
                }
              >
                Cancel
              </DialogClose>
            )}
            <Button
              disabled={challengeId ? code.length !== 6 : !valid}
              pending={pending}
              type="submit"
            >
              {challengeId
                ? token
                  ? "Send again"
                  : "Request withdrawal"
                : "Continue"}
            </Button>
          </DialogFooter>
        </form>
      </DialogPopup>
    </Dialog>
  )
}
