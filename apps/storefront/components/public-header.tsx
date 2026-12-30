import Link from "next/link"

import { Logo } from "@workspace/ui/components/brand"
import { Button } from "@workspace/ui/components/button"

import { getAgentPortalUrl } from "./links"

const links = [
  { href: "/checkers", label: "Checkers" },
  { href: "/faq", label: "Questions" },
  { href: getAgentPortalUrl("/login"), label: "Agent sign in" },
]

export function PublicHeader() {
  return (
    <header className="border-b">
      <nav
        aria-label="Main"
        className="mx-auto flex h-16 w-full max-w-5xl items-center gap-6 px-4 sm:px-8"
      >
        <Link className="mr-auto rounded-sm focus-ring" href="/">
          <Logo size="md" />
        </Link>
        {links.map((link) => (
          <Link
            className="hidden rounded-sm font-medium text-muted-foreground focus-ring transition-colors hover:text-foreground md:inline"
            href={link.href}
            key={link.href}
          >
            {link.label}
          </Link>
        ))}
        <Button render={<Link href="/recover" />} variant="outline">
          See my codes
        </Button>
      </nav>
    </header>
  )
}
