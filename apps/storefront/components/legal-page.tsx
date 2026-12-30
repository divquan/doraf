import type { ReactNode } from "react"

import { PublicPage, PublicTitle } from "./public-page"

export type LegalSections = readonly (readonly [id: string, title: string])[]

/** A long text with its contents beside it. */
export function LegalPage({
  title,
  updated,
  summary,
  sections,
  children,
}: {
  title: string
  updated: string
  summary: ReactNode
  sections: LegalSections
  children: ReactNode
}) {
  return (
    <PublicPage>
      <div className="flex flex-col gap-12">
        <PublicTitle title={title}>
          <p>{summary}</p>
          <p className="pt-3 text-sm">Last updated {updated}</p>
        </PublicTitle>
        <div className="flex flex-col gap-8 lg:flex-row lg:gap-12">
          <nav
            aria-label="Contents"
            className="shrink-0 lg:sticky lg:top-8 lg:w-64 lg:self-start"
          >
            <ol className="flex flex-col">
              {sections.map(([id, label], index) => (
                <li key={id}>
                  <a
                    className="flex gap-2 rounded-sm py-1 text-muted-foreground focus-ring transition-colors hover:text-foreground"
                    href={`#${id}`}
                  >
                    <span className="w-6 shrink-0 tabular-nums">
                      {index + 1}.
                    </span>
                    {label}
                  </a>
                </li>
              ))}
            </ol>
          </nav>
          <article className="flex max-w-2xl min-w-0 flex-col gap-8">
            {children}
          </article>
        </div>
      </div>
    </PublicPage>
  )
}

export function LegalSection({
  id,
  number,
  title,
  children,
}: {
  id: string
  number: string
  title: string
  children: ReactNode
}) {
  return (
    <section className="scroll-mt-8" id={id}>
      <h2 className="text-lg">
        {number}. {title}
      </h2>
      <div className="flex flex-col gap-3 pt-3 text-base text-pretty [&_a]:underline [&_a]:decoration-input [&_a]:underline-offset-4 [&_a]:hover:decoration-current [&_h3]:pt-3 [&_strong]:font-semibold [&_ul]:list-disc [&_ul]:pl-6">
        {children}
      </div>
    </section>
  )
}
