"use client"

import * as React from "react"
import Link from "next/link"
import { usePathname } from "next/navigation"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { Cancel01Icon, Menu01Icon } from "@hugeicons/core-free-icons"
import { type IconSvgElement } from "@hugeicons/react"

import { Logo } from "@workspace/ui/components/brand"
import { Button } from "@workspace/ui/components/button"
import { Icon } from "@workspace/ui/components/icon"
import { cn } from "@workspace/ui/lib/utils"

interface NavItem {
  href: string
  label: string
  icon: IconSvgElement
}

function isCurrent(pathname: string, href: string) {
  return pathname === href || pathname.startsWith(`${href}/`)
}

/**
 * The frame of both workspaces. The page title is on the page, so there is no
 * bar above it on a wide screen. On a phone, up to five places become tabs in
 * reach of the thumb; more than five open from a menu.
 */
function AppShell({
  nav,
  account,
  children,
}: {
  nav: NavItem[]
  /** Who is signed in, and the way out. */
  account: React.ReactNode
  children: React.ReactNode
}) {
  const pathname = usePathname()
  const [menuOpen, setMenuOpen] = React.useState(false)
  const tabs = nav.length <= 5
  const home = nav[0]?.href ?? "/"

  const links = (
    <nav aria-label="Main" className="flex flex-1 flex-col gap-1 px-3">
      {nav.map((item) => {
        const current = isCurrent(pathname, item.href)
        return (
          <Link
            aria-current={current ? "page" : undefined}
            className={cn(
              "flex h-10 items-center gap-3 rounded-md px-3 text-sm font-medium focus-ring transition-colors",
              current
                ? "bg-accent text-foreground"
                : "text-muted-foreground hover:bg-muted hover:text-foreground"
            )}
            href={item.href}
            key={item.href}
            onClick={() => setMenuOpen(false)}
          >
            <Icon
              className={cn(current && "text-mark")}
              icon={item.icon}
              size="md"
            />
            {item.label}
          </Link>
        )
      })}
    </nav>
  )

  return (
    <div className="flex min-h-svh flex-col lg:flex-row">
      <a
        className="sr-only z-50 rounded-md bg-primary px-4 py-2 text-primary-foreground focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
        href="#content"
      >
        Skip to content
      </a>

      <aside className="hidden w-64 shrink-0 border-r lg:block">
        <div className="sticky top-0 flex h-svh flex-col gap-6 overflow-y-auto pt-6">
          <Link className="mx-6 w-fit rounded-sm focus-ring" href={home}>
            <Logo />
          </Link>
          {links}
          <div className="border-t p-3">{account}</div>
        </div>
      </aside>

      <header className="sticky top-0 z-30 flex h-14 items-center justify-between border-b bg-background px-4 lg:hidden">
        <Link className="rounded-sm focus-ring" href={home}>
          <Logo />
        </Link>
        {tabs ? null : (
          <DialogPrimitive.Root onOpenChange={setMenuOpen} open={menuOpen}>
            <DialogPrimitive.Trigger
              aria-label="Open menu"
              render={<Button size="icon" variant="ghost" />}
            >
              <Icon icon={Menu01Icon} size="md" />
            </DialogPrimitive.Trigger>
            <DialogPrimitive.Portal>
              <DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-scrim transition-opacity duration-200 data-[ending-style]:opacity-0 data-[starting-style]:opacity-0" />
              <DialogPrimitive.Popup className="fixed inset-y-0 right-0 z-50 flex w-72 flex-col gap-4 overflow-y-auto bg-popover pt-2 shadow-modal transition-transform duration-200 outline-none data-[ending-style]:translate-x-full data-[starting-style]:translate-x-full">
                <div className="flex items-center justify-between pr-4 pl-6">
                  <DialogPrimitive.Title className="font-medium">
                    Menu
                  </DialogPrimitive.Title>
                  <DialogPrimitive.Close
                    aria-label="Close menu"
                    render={<Button size="icon" variant="ghost" />}
                  >
                    <Icon icon={Cancel01Icon} size="md" />
                  </DialogPrimitive.Close>
                </div>
                {links}
                <div className="border-t p-3">{account}</div>
              </DialogPrimitive.Popup>
            </DialogPrimitive.Portal>
          </DialogPrimitive.Root>
        )}
      </header>

      <main
        className="min-w-0 flex-1 px-4 py-6 sm:px-8 sm:py-8"
        id="content"
        tabIndex={-1}
      >
        <div className="mx-auto w-full max-w-6xl">{children}</div>
      </main>

      {tabs ? (
        <nav
          aria-label="Main"
          className="sticky bottom-0 z-30 grid auto-cols-fr grid-flow-col border-t bg-background safe-bottom lg:hidden"
        >
          {nav.map((item) => {
            const current = isCurrent(pathname, item.href)
            return (
              <Link
                aria-current={current ? "page" : undefined}
                className={cn(
                  "flex h-14 flex-col items-center justify-center gap-1 text-xs font-medium focus-ring transition-colors",
                  current ? "text-foreground" : "text-muted-foreground"
                )}
                href={item.href}
                key={item.href}
              >
                <Icon
                  className={cn(current && "text-mark")}
                  icon={item.icon}
                  size="md"
                />
                {item.label}
              </Link>
            )
          })}
        </nav>
      ) : null}
    </div>
  )
}

/** The signed-in person at the foot of the navigation. */
function AccountBlock({
  name,
  detail,
  action,
}: {
  name: string
  detail: string
  action: React.ReactNode
}) {
  return (
    <div className="flex items-center gap-2 pl-3">
      <div className="min-w-0 flex-1">
        <p className="truncate font-medium">{name}</p>
        <p className="truncate text-xs text-muted-foreground tabular-nums">
          {detail}
        </p>
      </div>
      {action}
    </div>
  )
}

export { AccountBlock, AppShell, type NavItem }
