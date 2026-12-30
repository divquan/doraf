import type { Metadata } from "next"

import { Card, Section } from "@workspace/ui/components/card"
import { Detail, DetailList } from "@workspace/ui/components/list"
import { Page, PageHeader } from "@workspace/ui/components/page"
import { ThemeSelector } from "@workspace/ui/components/theme"

import { SignOutButton } from "@/components/sign-out-button"
import { roleName } from "@/lib/labels"
import { currentOperator } from "@/lib/workspace"

export const metadata: Metadata = { title: "Settings" }

export default async function SettingsPage() {
  const operator = await currentOperator()

  return (
    <Page className="max-w-2xl">
      <PageHeader title="Settings" />
      <Section title="Account">
        <Card>
          <DetailList>
            <Detail label="Name">{operator.displayName}</Detail>
            <Detail label="Role">{roleName[operator.role]}</Detail>
          </DetailList>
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
    </Page>
  )
}
