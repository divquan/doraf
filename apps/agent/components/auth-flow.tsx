"use client"

import { type FormEvent, useRef, useState } from "react"
import { useRouter } from "next/navigation"

import { Alert } from "@workspace/ui/components/alert"
import { Logo } from "@workspace/ui/components/brand"
import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { messageOf, send } from "@workspace/ui/lib/request"

import { CodeStep } from "@/components/code-step"
import { sitePage } from "@/lib/storefront-url"

type Step = "phone" | "code" | "name"

interface Challenge {
  challengeId: string
}

const titles: Record<Step, string> = {
  phone: "Sign in or open your store",
  code: "Enter the code",
  name: "Welcome. What is your name?",
}

/**
 * One way in for everyone: a phone number, then a code. Only a number without a
 * store is then asked for a name, so nobody has to know which one they need.
 */
export function AuthFlow() {
  const router = useRouter()
  const codeForm = useRef<HTMLFormElement>(null)
  const [step, setStep] = useState<Step>("phone")
  const [phone, setPhone] = useState("")
  const [challenge, setChallenge] = useState<Challenge | null>(null)
  const [code, setCode] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)
  const [otherNumber, setOtherNumber] = useState(false)

  async function run(action: () => Promise<void>): Promise<boolean> {
    setError(null)
    setPending(true)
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
    setChallenge(
      await send<Challenge>("/api/agent-auth/login/otp", { body: { phone } })
    )
    setCode("")
    setStep("code")
  }

  function enter() {
    router.push("/dashboard")
    router.refresh()
  }

  function verify(event: FormEvent) {
    event.preventDefault()
    void run(async () => {
      // Ready for another try if this one is wrong.
      setCode("")
      const { isNew } = await send<{ isNew: boolean }>(
        "/api/agent-auth/login/verify",
        { body: { challengeId: challenge?.challengeId, code } }
      )
      if (isNew) setStep("name")
      else enter()
    })
  }

  function complete(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const name = String(new FormData(event.currentTarget).get("name") ?? "")
    void run(async () => {
      await send("/api/agent-auth/registration/complete", {
        body: { name: name.trim() },
      })
      enter()
    })
  }

  function changeNumber(hasStore: boolean) {
    setOtherNumber(hasStore)
    if (hasStore) setPhone("")
    setError(null)
    setStep("phone")
  }

  return (
    <main className="mx-auto flex min-h-svh w-full max-w-md flex-col gap-8 px-4 py-8 sm:justify-center">
      <Logo className="self-start" size="md" />
      <Card>
        <h1 className="text-xl">{titles[step]}</h1>

        {error ? <Alert variant="destructive">{error}</Alert> : null}

        {step === "phone" ? (
          <form
            onSubmit={(event) => {
              event.preventDefault()
              void run(requestCode)
            }}
          >
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="phone">Phone number</FieldLabel>
                <Input
                  autoComplete="tel"
                  id="phone"
                  inputMode="tel"
                  onChange={(event) => setPhone(event.target.value)}
                  placeholder="024 123 4567"
                  required
                  value={phone}
                />
                <FieldDescription>
                  {otherNumber
                    ? "Enter the number you opened your store with. We text you a code."
                    : "New or returning, we text you a code. There is no password."}
                </FieldDescription>
                {otherNumber ? null : (
                  <FieldDescription>
                    We pay your earnings to this number, so use the one with
                    your Mobile Money.
                  </FieldDescription>
                )}
              </Field>
              <Button pending={pending} size="lg" type="submit">
                Text me a code
              </Button>
            </FieldGroup>
          </form>
        ) : null}

        {step === "code" && challenge ? (
          <form onSubmit={verify} ref={codeForm}>
            <FieldGroup>
              <CodeStep
                disabled={pending}
                id="code"
                onChange={setCode}
                onComplete={() => codeForm.current?.requestSubmit()}
                onResend={() => run(requestCode)}
                sentTo={phone.trim()}
                value={code}
              />
              <Button
                disabled={code.length !== 6}
                pending={pending}
                size="lg"
                type="submit"
              >
                Continue
              </Button>
              <Button
                disabled={pending}
                onClick={() => changeNumber(false)}
                type="button"
                variant="ghost"
              >
                Use another number
              </Button>
            </FieldGroup>
          </form>
        ) : null}

        {step === "name" ? (
          <form onSubmit={complete}>
            <FieldGroup>
              <p className="text-pretty text-muted-foreground">
                <span className="whitespace-nowrap text-foreground tabular-nums">
                  {phone.trim()}
                </span>{" "}
                does not have a store yet. Tell us your name to open one.
              </p>
              <Field>
                <FieldLabel htmlFor="name">Full name</FieldLabel>
                <Input
                  autoComplete="name"
                  autoFocus
                  id="name"
                  maxLength={120}
                  minLength={2}
                  name="name"
                  required
                />
                <FieldDescription>
                  Buyers see this until you name your store.
                </FieldDescription>
              </Field>
              <Button pending={pending} size="lg" type="submit">
                Open my store
              </Button>
              <Button
                disabled={pending}
                onClick={() => changeNumber(true)}
                type="button"
                variant="ghost"
              >
                I already have a store
              </Button>
            </FieldGroup>
          </form>
        ) : null}
      </Card>

      {step === "name" ? (
        <p className="text-pretty text-muted-foreground">
          By opening a store you accept the{" "}
          <a className="text-link" href={sitePage("/terms-of-service")}>
            terms
          </a>{" "}
          and the{" "}
          <a className="text-link" href={sitePage("/privacy-policy")}>
            privacy policy
          </a>
          .
        </p>
      ) : null}
    </main>
  )
}
