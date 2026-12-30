"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"
import {
  Home01Icon,
  Settings02Icon,
  ShoppingBag01Icon,
  Store01Icon,
  Wallet02Icon,
} from "@hugeicons/core-free-icons"

import { Alert } from "@workspace/ui/components/alert"
import {
  AccountBlock,
  AppShell,
  type NavItem,
} from "@workspace/ui/components/app-shell"
import { Button } from "@workspace/ui/components/button"

import { OnboardingDialog } from "@/components/onboarding-dialog"
import { SignOutButton } from "@/components/sign-out-button"
import { type Agent, type Onboarding } from "@/lib/types"

const nav: NavItem[] = [
  { href: "/dashboard", label: "Home", icon: Home01Icon },
  { href: "/orders", label: "Orders", icon: ShoppingBag01Icon },
  { href: "/my-store", label: "Store", icon: Store01Icon },
  { href: "/earnings", label: "Earnings", icon: Wallet02Icon },
  { href: "/settings", label: "Settings", icon: Settings02Icon },
]

export function WorkspaceShell({
  agent,
  onboarding,
  children,
}: {
  agent: Agent
  onboarding: Onboarding | null
  children: React.ReactNode
}) {
  const router = useRouter()
  const suspended = agent.status === "SUSPENDED"
  const [unfinished, setUnfinished] = useState(
    !suspended && onboarding !== null && onboarding.status !== "COMPLETED"
  )
  const [open, setOpen] = useState(unfinished)

  return (
    <AppShell
      account={
        <AccountBlock
          action={<SignOutButton iconOnly />}
          detail={agent.phoneMask}
          name={agent.name}
        />
      }
      nav={nav}
    >
      {suspended ? (
        <Alert
          className="mb-6"
          title="Your account is suspended"
          variant="warning"
        >
          You can look at your records, but your store cannot sell and nothing
          can be changed.{" "}
          <a
            className="text-link"
            href="mailto:support@dashchecker.com?subject=Suspended%20agent%20account"
          >
            Write to support
          </a>
          .
        </Alert>
      ) : null}
      {unfinished && !open ? (
        <Alert
          action={<Button onClick={() => setOpen(true)}>Finish setup</Button>}
          className="mb-6"
          title="Your store is not ready to sell yet"
        >
          A few steps are left. It takes about two minutes.
        </Alert>
      ) : null}

      {children}

      {onboarding && unfinished ? (
        <OnboardingDialog
          initial={onboarding}
          onFinished={() => {
            setOpen(false)
            setUnfinished(false)
            router.refresh()
          }}
          onOpenChange={setOpen}
          open={open}
        />
      ) : null}
    </AppShell>
  )
}
