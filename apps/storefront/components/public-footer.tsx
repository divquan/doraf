import Link from "next/link"

import { Logo } from "@workspace/ui/components/brand"

import { getAgentPortalUrl } from "./links"

const siteLinks = [
  { href: "/checkers", label: "Checkers" },
  { href: "/faq", label: "Questions" },
  { href: "/recover", label: "See my codes" },
  { href: getAgentPortalUrl("/login"), label: "Agent sign in" },
]
const legalLinks = [
  { href: "/terms-of-service", label: "Terms" },
  { href: "/privacy-policy", label: "Privacy" },
]

/** `compact` on an agent's store, which is the agent's page and not ours. */
export function PublicFooter({ compact = false }: { compact?: boolean }) {
  const links = compact
    ? [{ href: getAgentPortalUrl(), label: "Sell checkers" }, ...legalLinks]
    : [...siteLinks, ...legalLinks]
  return (
    <footer className="mt-auto border-t">
      <div
        className={`mx-auto flex w-full flex-col gap-4 px-4 py-6 sm:flex-row sm:items-center sm:justify-between ${
          compact ? "max-w-2xl" : "max-w-5xl sm:px-8"
        }`}
      >
        <Link className="w-fit rounded-sm focus-ring" href="/">
          <Logo />
        </Link>
        <div className="flex flex-wrap gap-x-6 gap-y-3 text-muted-foreground">
          {links.map((link) => (
            <Link
              className="rounded-sm focus-ring transition-colors hover:text-foreground"
              href={link.href}
              key={link.href}
            >
              {link.label}
            </Link>
          ))}
        </div>
      </div>
    </footer>
  )
}
