"use client"

import { type FormEvent, useState } from "react"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { CodeInput } from "@workspace/ui/components/input-otp"

import { VoucherSlip } from "./_storefront/voucher-slip"

interface RecoveredPurchase {
  orderReference: string
  product: { code: string; name: string }
  vouchers: { position: number; serialNumber: string; pin: string }[]
  usageReminder: string
}

const copy = {
  reference: {
    title: "See your codes again",
    text: "Enter the order reference from your receipt or SMS. It starts with DRF.",
  },
  code: {
    title: "Enter the code we sent",
    text: "If the order was paid, a six-digit code is on its way to the phone the checker was sent to.",
  },
  done: {
    title: "Your codes",
    text: "Keep them private until you have used them.",
  },
} as const

export function BuyerRecoveryFlow() {
  const [reference, setReference] = useState("")
  const [challengeId, setChallengeId] = useState<string | null>(null)
  const [code, setCode] = useState("")
  const [purchase, setPurchase] = useState<RecoveredPurchase | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState<"send" | "resend" | "verify" | null>(
    null
  )
  const [resent, setResent] = useState(false)

  const step = purchase ? "done" : challengeId ? "code" : "reference"

  async function run(
    kind: NonNullable<typeof pending>,
    action: () => Promise<void>
  ) {
    setError(null)
    setPending(kind)
    try {
      await action()
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : "That did not work. Try again."
      )
    } finally {
      setPending(null)
    }
  }

  async function sendCode() {
    const response = await fetch("/api/buyer-recovery/request", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ orderReference: reference.trim() }),
    })
    const result = await readResponse<{ challengeId: string }>(response)
    setChallengeId(result.challengeId)
    setCode("")
  }

  function request(event: FormEvent) {
    event.preventDefault()
    void run("send", sendCode)
  }

  function verify(event?: FormEvent) {
    event?.preventDefault()
    void run("verify", async () => {
      const verified = await readResponse<{ recoveryToken: string }>(
        await fetch("/api/buyer-recovery/verify", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({ challengeId, code }),
        })
      )
      const vouchers = await fetch("/api/buyer-recovery/vouchers", {
        cache: "no-store",
        headers: { authorization: `Bearer ${verified.recoveryToken}` },
      })
      setPurchase(await readResponse<RecoveredPurchase>(vouchers))
      setCode("")
    })
  }

  function startAgain() {
    setReference("")
    setChallengeId(null)
    setCode("")
    setPurchase(null)
    setError(null)
    setResent(false)
  }

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-1">
        <h1 className="text-xl">{copy[step].title}</h1>
        <p className="text-pretty text-muted-foreground">{copy[step].text}</p>
      </header>

      {error ? <Alert variant="destructive">{error}</Alert> : null}

      {step === "reference" ? (
        <Card>
          <form onSubmit={request}>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="recovery-reference">
                  Order reference
                </FieldLabel>
                <Input
                  autoCapitalize="none"
                  autoComplete="off"
                  className="font-mono"
                  id="recovery-reference"
                  onChange={(event) => setReference(event.target.value)}
                  pattern="\s*DRF-[A-Fa-f0-9]{24}\s*"
                  placeholder="DRF-…"
                  required
                  spellCheck={false}
                  title="DRF- followed by 24 letters and numbers"
                  value={reference}
                />
              </Field>
              <Button pending={pending === "send"} size="lg" type="submit">
                Send me a code
              </Button>
            </FieldGroup>
          </form>
        </Card>
      ) : null}

      {step === "code" ? (
        <Card>
          <form onSubmit={verify}>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="recovery-code">Code</FieldLabel>
                <CodeInput
                  autoFocus
                  id="recovery-code"
                  onChange={setCode}
                  required
                  value={code}
                />
                <FieldDescription>
                  For the buyer&apos;s safety we never say whether a reference
                  exists or which phone it belongs to.
                </FieldDescription>
              </Field>
              <Button
                disabled={code.length !== 6}
                pending={pending === "verify"}
                size="lg"
                type="submit"
              >
                Show my codes
              </Button>
              <div className="flex flex-wrap justify-between gap-2">
                <Button
                  disabled={pending !== null}
                  onClick={startAgain}
                  size="sm"
                  type="button"
                  variant="ghost"
                >
                  Change the reference
                </Button>
                <Button
                  disabled={pending !== null}
                  onClick={() =>
                    run("resend", async () => {
                      await sendCode()
                      setResent(true)
                    })
                  }
                  pending={pending === "resend"}
                  size="sm"
                  type="button"
                  variant="ghost"
                >
                  {resent ? "Sent. Send again" : "Send again"}
                </Button>
              </div>
            </FieldGroup>
          </form>
        </Card>
      ) : null}

      {purchase ? (
        <>
          {purchase.vouchers.map((voucher) => (
            <VoucherSlip
              key={voucher.position}
              pin={voucher.pin}
              position={voucher.position}
              product={purchase.product.name}
              serialNumber={voucher.serialNumber}
              total={purchase.vouchers.length}
            />
          ))}
          <p className="text-pretty text-muted-foreground">
            {purchase.usageReminder}
          </p>
          <Button onClick={startAgain} type="button" variant="outline">
            Look up another order
          </Button>
        </>
      ) : null}
    </div>
  )
}

async function readResponse<T>(response: Response): Promise<T> {
  const body = (await response.json().catch(() => ({}))) as {
    message?: string | string[]
  }
  if (!response.ok) {
    const { message } = body
    throw new Error(
      Array.isArray(message)
        ? message.join(". ")
        : (message ?? "That did not work. Try again.")
    )
  }
  return body as T
}
