"use client"

import { useState } from "react"
import Link from "next/link"
import { ShoppingBag01Icon, WhatsappIcon } from "@hugeicons/core-free-icons"

import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import { Empty } from "@workspace/ui/components/empty"
import { Icon } from "@workspace/ui/components/icon"
import { money } from "@workspace/ui/lib/format"

import { PublicFooter } from "../public-footer"
import { Checkout } from "./checkout"
import { type StorefrontProduct } from "./types"

export interface StorefrontAgent {
  displayName: string
  storeName?: string
  tagline?: string | null
  logoUrl?: string | null
  bannerUrl?: string | null
  whatsappNumber?: string | null
  announcement?: string | null
}

/** An agent's store: whose it is, what it sells, and one button per checker. */
export function Store({
  agent,
  webSalesId,
  products,
}: {
  agent: StorefrontAgent
  webSalesId: string
  products: StorefrontProduct[]
}) {
  // The product stays set after closing, so the dialog keeps its content while
  // it leaves and an unfinished order is still there when it comes back.
  const [product, setProduct] = useState<StorefrontProduct | null>(null)
  const [open, setOpen] = useState(false)
  const name = agent.storeName || agent.displayName
  const whatsapp = agent.whatsappNumber?.replace(/[^0-9]/g, "")

  return (
    <div className="flex min-h-svh flex-col">
      {agent.announcement ? (
        <p className="border-b bg-mark-subtle px-4 py-2 text-center text-pretty">
          {agent.announcement}
        </p>
      ) : null}

      <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-8 px-4 py-6 sm:py-12">
        <header className="flex flex-col gap-4">
          {agent.bannerUrl ? (
            /* eslint-disable-next-line @next/next/no-img-element */
            <img
              alt=""
              className="aspect-banner w-full rounded-lg object-cover"
              src={agent.bannerUrl}
            />
          ) : null}
          <div className="flex items-center gap-4">
            {agent.logoUrl ? (
              /* eslint-disable-next-line @next/next/no-img-element */
              <img
                alt=""
                className="size-14 shrink-0 rounded-md border bg-card object-cover"
                src={agent.logoUrl}
              />
            ) : (
              <span
                aria-hidden="true"
                className="flex size-14 shrink-0 items-center justify-center rounded-md bg-primary text-xl font-semibold text-primary-foreground"
              >
                {name.charAt(0).toUpperCase()}
              </span>
            )}
            <div className="flex min-w-0 flex-col gap-1">
              <h1 className="text-xl">{name}</h1>
              {agent.tagline ? (
                <p className="text-pretty text-muted-foreground">
                  {agent.tagline}
                </p>
              ) : null}
            </div>
          </div>
        </header>

        <section aria-label="Checkers" className="flex flex-col gap-4">
          <Card flush>
            {products.length === 0 ? (
              <Empty
                icon={ShoppingBag01Icon}
                title="Nothing for sale right now"
              >
                Check back soon
                {whatsapp ? ", or ask the store on WhatsApp" : ""}.
              </Empty>
            ) : (
              <ul className="divide-y">
                {products.map((item) => (
                  <li
                    className="flex flex-col gap-4 p-4 sm:flex-row sm:items-center sm:gap-6 sm:p-6"
                    key={item.id}
                  >
                    <div className="flex min-w-0 flex-1 flex-col gap-1">
                      <h2 className="text-base">{item.name}</h2>
                      <p className="text-pretty text-muted-foreground">
                        {item.scopeDisclosure}
                      </p>
                    </div>
                    <div className="flex shrink-0 items-center justify-between gap-6">
                      <span className="text-lg font-semibold tabular-nums">
                        {money(item.retailPriceMinor)}
                      </span>
                      <Button
                        aria-label={`Buy ${item.name}`}
                        className="min-w-24"
                        onClick={() => {
                          setProduct(item)
                          setOpen(true)
                        }}
                        size="lg"
                      >
                        Buy
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </Card>
          <p className="text-pretty text-muted-foreground">
            Pay with Mobile Money. Your serial number and PIN arrive by SMS as
            soon as you have paid.
          </p>
        </section>

        <div className="flex flex-wrap gap-3">
          {whatsapp ? (
            <Button
              render={
                <a
                  href={`https://wa.me/${whatsapp}?text=${encodeURIComponent(
                    `Hi ${name}, I need help with a checker.`
                  )}`}
                  rel="noopener noreferrer"
                  target="_blank"
                />
              }
              variant="outline"
            >
              <Icon icon={WhatsappIcon} />
              Ask on WhatsApp
            </Button>
          ) : null}
          <Button render={<Link href="/recover" />} variant="outline">
            Already paid? See your codes
          </Button>
        </div>
      </main>

      {product ? (
        <Checkout
          key={product.id}
          onOpenChange={setOpen}
          open={open}
          product={product}
          webSalesId={webSalesId}
        />
      ) : null}

      <PublicFooter compact />
    </div>
  )
}
