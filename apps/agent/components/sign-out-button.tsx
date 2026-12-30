"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"
import { Logout01Icon } from "@hugeicons/core-free-icons"

import { Button } from "@workspace/ui/components/button"
import { Icon } from "@workspace/ui/components/icon"

export function SignOutButton({ iconOnly = false }: { iconOnly?: boolean }) {
  const router = useRouter()
  const [pending, setPending] = useState(false)

  async function signOut() {
    setPending(true)
    await fetch("/api/agent-auth/logout", { method: "POST" }).catch(() => null)
    router.push("/login")
    router.refresh()
  }

  if (iconOnly) {
    return (
      <Button
        aria-label="Sign out"
        onClick={signOut}
        pending={pending}
        size="icon-sm"
        title="Sign out"
        variant="ghost"
      >
        {pending ? null : <Icon icon={Logout01Icon} />}
      </Button>
    )
  }
  return (
    <Button onClick={signOut} pending={pending} variant="outline">
      Sign out
    </Button>
  )
}
