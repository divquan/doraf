"use client"

import {
  BoxIcon,
  DashboardSquare01Icon,
  MoneyReceiveCircleIcon,
  ReturnRequestIcon,
  Settings02Icon,
  ShoppingBag01Icon,
  UserAdd02Icon,
  UserGroupIcon,
} from "@hugeicons/core-free-icons"

import {
  AccountBlock,
  AppShell,
  type NavItem,
} from "@workspace/ui/components/app-shell"

import { SignOutButton } from "@/components/sign-out-button"
import { roleName } from "@/lib/labels"
import { type Operator } from "@/lib/types"

const nav: Array<NavItem & { administratorOnly?: boolean }> = [
  { href: "/dashboard", label: "Dashboard", icon: DashboardSquare01Icon },
  { href: "/orders", label: "Orders", icon: ShoppingBag01Icon },
  { href: "/inventory", label: "Inventory", icon: BoxIcon },
  {
    href: "/withdrawals",
    label: "Withdrawals",
    icon: MoneyReceiveCircleIcon,
    administratorOnly: true,
  },
  {
    href: "/refunds",
    label: "Refunds",
    icon: ReturnRequestIcon,
    administratorOnly: true,
  },
  {
    href: "/agents",
    label: "Agents",
    icon: UserGroupIcon,
    administratorOnly: true,
  },
  {
    href: "/operators",
    label: "Operators",
    icon: UserAdd02Icon,
    administratorOnly: true,
  },
  { href: "/settings", label: "Settings", icon: Settings02Icon },
]

export function WorkspaceShell({
  operator,
  children,
}: {
  operator: Operator
  children: React.ReactNode
}) {
  const allowed = nav.filter(
    (item) => !item.administratorOnly || operator.role === "ADMINISTRATOR"
  )
  return (
    <AppShell
      account={
        <AccountBlock
          action={<SignOutButton iconOnly />}
          detail={roleName[operator.role]}
          name={operator.displayName}
        />
      }
      nav={allowed}
    >
      {children}
    </AppShell>
  )
}
