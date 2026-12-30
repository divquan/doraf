"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"
import { startAuthentication } from "@simplewebauthn/browser"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import { send } from "@workspace/ui/lib/request"

import { passkeyProblem } from "@/lib/passkey"

interface Challenge {
  ceremonyId: string
  options: Parameters<typeof startAuthentication>[0]["optionsJSON"]
}

export function PasskeyLogin() {
  const router = useRouter()
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  async function signIn() {
    setError(null)
    setPending(true)
    try {
      const { ceremonyId, options } = await send<Challenge>(
        "/api/passkeys/authentication/options"
      )
      const response = await startAuthentication({ optionsJSON: options })
      await send("/api/passkeys/authentication/verify", {
        body: { ceremonyId, response },
      })
      router.replace("/dashboard")
      router.refresh()
    } catch (cause) {
      setError(passkeyProblem(cause))
      setPending(false)
    }
  }

  return (
    <>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Button onClick={signIn} pending={pending} size="lg">
        Sign in with passkey
      </Button>
    </>
  )
}
