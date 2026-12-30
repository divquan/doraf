"use client"

import { type FormEvent, useRef, useState } from "react"
import Link from "next/link"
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

type Mode = "login" | "register"
type Step = "phone" | "code" | "name"

interface Challenge {
  challengeId: string
  phoneMask: string
}

/** Signing in and registering: a phone number, then a code, then a name. */
export function AuthFlow({ mode }: { mode: Mode }) {
  const router = useRouter()
  const codeForm = useRef<HTMLFormElement>(null)
  const [step, setStep] = useState<Step>("phone")
  const [phone, setPhone] = useState("")
  const [challenge, setChallenge] = useState<Challenge | null>(null)
  const [code, setCode] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)
  const registering = mode === "register"
  const path = `/api/agent-auth/${registering ? "registration" : "login"}`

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
    setChallenge(await send<Challenge>(`${path}/otp`, { body: { phone } }))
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
      await send(`${path}/verify`, {
        body: { challengeId: challenge?.challengeId, code },
      })
      if (registering) setStep("name")
      else enter()
    })
  }

  function complete(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const name = String(new FormData(event.currentTarget).get("name") ?? "")
    void run(async () => {
      await send(`${path}/complete`, { body: { name: name.trim() } })
      enter()
    })
  }

  const title =
    step === "code"
      ? "Enter the code"
      : step === "name"
        ? "What is your name?"
        : registering
          ? "Open your store"
          : "Sign in"

  return (
    <main className="mx-auto flex min-h-svh w-full max-w-md flex-col gap-8 px-4 py-8 sm:justify-center">
      <Logo className="self-start" size="md" />
      <Card>
        <h1 className="text-xl">{title}</h1>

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
                  {registering
                    ? "We text you a code. Your earnings are paid to this number, so use the one with your Mobile Money."
                    : "We text you a code. There is no password."}
                </FieldDescription>
              </Field>
              <Button pending={pending} size="lg" type="submit">
                Send code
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
                phoneMask={challenge.phoneMask}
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
                onClick={() => {
                  setStep("phone")
                  setError(null)
                }}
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
                Create account
              </Button>
            </FieldGroup>
          </form>
        ) : null}
      </Card>

      {step === "name" ? null : (
        <div className="flex flex-col gap-2 text-pretty text-muted-foreground">
          <p>
            {registering ? "Already have a store? " : "New here? "}
            <Link
              className="text-link text-foreground"
              href={registering ? "/login" : "/register"}
            >
              {registering ? "Sign in" : "Open a store"}
            </Link>
          </p>
          {registering ? (
            <p>
              By continuing you accept the{" "}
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
        </div>
      )}
    </main>
  )
}
