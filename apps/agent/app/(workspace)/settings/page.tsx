import type { Metadata } from "next"

import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Detail, DetailList } from "@workspace/ui/components/list"
import { Page, PageHeader } from "@workspace/ui/components/page"
import { ThemeSelector } from "@workspace/ui/components/theme"

import { SignOutButton } from "@/components/sign-out-button"
import { sitePage } from "@/lib/storefront-url"
import { currentAgent } from "@/lib/workspace"

export const metadata: Metadata = { title: "Settings" }

export default async function SettingsPage() {
  const agent = await currentAgent()

  return (
    <Page className="max-w-2xl">
      <PageHeader title="Settings" />
      <Section title="Account">
        <Card>
          <DetailList>
            <Detail label="Name">{agent.name}</Detail>
            <Detail label="Phone number">
              <span className="tabular-nums">{agent.phoneMask}</span>
            </Detail>
          </DetailList>
          <p className="text-pretty text-muted-foreground">
            You sign in with a code sent to this number, and your earnings are
            paid to it. Write to support if you lose it.
          </p>
          <div>
            <SignOutButton />
          </div>
        </Card>
      </Section>
      <Section title="Appearance">
        <Card>
          <ThemeSelector />
        </Card>
      </Section>
      <Section title="Help">
        <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
          <Button
            render={
              <a href="mailto:support@dashchecker.com?subject=Agent%20support" />
            }
            variant="outline"
          >
            Write to support
          </Button>
          <a className="text-link" href={sitePage("/faq")}>
            Questions
          </a>
          <a className="text-link" href={sitePage("/terms-of-service")}>
            Terms
          </a>
          <a className="text-link" href={sitePage("/privacy-policy")}>
            Privacy
          </a>
        </div>
      </Section>
    </Page>
  )
}
