import type { Metadata } from "next"
import { ArrowDown01Icon } from "@hugeicons/core-free-icons"

import { Card } from "@workspace/ui/components/card"
import { Icon } from "@workspace/ui/components/icon"

import { faqItems } from "@/components/content"
import { PublicPage, PublicTitle } from "@/components/public-page"

export const metadata: Metadata = {
  title: "Questions",
  description:
    "Buying a checker, getting your codes, selling as an agent, and getting paid.",
}

const groups = [
  { title: "Buying", category: "Buying" },
  { title: "Selling", category: "Selling" },
] as const

export default function FaqPage() {
  return (
    <PublicPage>
      <div className="flex flex-col gap-8">
        <PublicTitle title="Questions" />
        <div className="grid items-start gap-8 lg:grid-cols-2">
          {groups.map((group) => (
            <section className="flex flex-col gap-4" key={group.category}>
              <h2 className="text-lg">{group.title}</h2>
              <Card flush>
                <div className="divide-y">
                  {faqItems
                    .filter((item) => item.category === group.category)
                    .map((item) => (
                      <details className="group" key={item.question}>
                        <summary className="flex cursor-pointer list-none items-center justify-between gap-4 p-4 font-medium focus-ring transition-colors hover:bg-muted sm:px-6">
                          {item.question}
                          <Icon
                            className="text-muted-foreground transition-transform group-open:rotate-180"
                            icon={ArrowDown01Icon}
                          />
                        </summary>
                        <p className="px-4 pb-4 text-pretty text-muted-foreground sm:px-6">
                          {item.answer}
                        </p>
                      </details>
                    ))}
                </div>
              </Card>
            </section>
          ))}
        </div>
      </div>
    </PublicPage>
  )
}
