"use client"

import { type FormEvent, useState } from "react"
import { useRouter } from "next/navigation"
import { startRegistration } from "@simplewebauthn/browser"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { send } from "@workspace/ui/lib/request"

import { passkeyProblem } from "@/lib/passkey"

interface Challenge {
  ceremonyId: string
  options: Parameters<typeof startRegistration>[0]["optionsJSON"]
}

export function PasskeyEnrollment() {
  const router = useRouter()
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  async function enroll(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    setError(null)
    setPending(true)
    try {
      const { ceremonyId, options } = await send<Challenge>(
        "/api/passkeys/registration/options",
        {
          body: {
            enrollmentToken: String(form.get("enrollmentToken")).trim(),
            credentialName: String(form.get("credentialName")).trim(),
          },
        }
      )
      const response = await startRegistration({ optionsJSON: options })
      await send("/api/passkeys/registration/verify", {
        body: { ceremonyId, response },
      })
      router.replace("/login?enrolled=1")
    } catch (cause) {
      setError(passkeyProblem(cause))
      setPending(false)
    }
  }

  return (
    // As POST, the code cannot end up in the address if the form is sent before
    // the page is ready.
    <form method="post" onSubmit={enroll}>
      <FieldGroup>
        {error ? <Alert variant="destructive">{error}</Alert> : null}
        <Field>
          <FieldLabel htmlFor="enrollmentToken">Invitation code</FieldLabel>
          <Input
            autoComplete="one-time-code"
            className="font-mono"
            id="enrollmentToken"
            name="enrollmentToken"
            required
            spellCheck={false}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="credentialName">Name of this device</FieldLabel>
          <Input
            defaultValue="This device"
            id="credentialName"
            maxLength={80}
            name="credentialName"
            required
          />
          <FieldDescription>
            So you can tell your passkeys apart later.
          </FieldDescription>
        </Field>
        <Button pending={pending} size="lg" type="submit">
          Create passkey
        </Button>
      </FieldGroup>
    </form>
  )
}
