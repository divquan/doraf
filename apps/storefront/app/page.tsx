import type { Metadata } from "next"
import Image from "next/image"

import { Button } from "@workspace/ui/components/button"

import { getAgentPortalUrl } from "@/components/links"
import { PublicPage } from "@/components/public-page"

export const metadata: Metadata = {
  title: { absolute: "Dashchecker: sell WAEC checkers, keep the profit" },
  description:
    "Get a store link, sell genuine WAEC result checkers, and earn on every sale.",
}

const steps = [
  {
    title: "Open your store",
    text: "Register with your phone number and set your prices.",
  },
  {
    title: "Share the link",
    text: "On WhatsApp, on Facebook, or as a code to scan.",
  },
  {
    title: "Your customer pays",
    text: "With Mobile Money. The serial number and PIN reach them by SMS.",
  },
  {
    title: "You keep the profit",
    text: "It is in your balance at once. Withdraw it to Mobile Money.",
  },
]

export default function HomePage() {
  return (
    <PublicPage>
      <div className="flex flex-col gap-12">
        <section className="grid items-center gap-8 lg:grid-cols-2 lg:gap-12">
          <div className="flex flex-col items-start gap-6">
            <h1 className="text-2xl sm:text-3xl">
              Sell WAEC checkers. Keep the profit.
            </h1>
            <p className="max-w-lg text-lg text-pretty text-muted-foreground">
              Your own store link, with no stock to buy. We hold the checkers,
              take the payment and send the codes.
            </p>
            <Button render={<a href={getAgentPortalUrl()} />} size="lg">
              Open your store
            </Button>
          </div>
          <Image
            alt="A shop owner in Ghana showing a customer a checker on a phone"
            className="w-full rounded-lg object-cover"
            height={848}
            priority
            sizes="(min-width: 1024px) 32rem, 100vw"
            src="/ghanaian-storefront-product-shot.jpg"
            width={1264}
          />
        </section>

        <section aria-labelledby="how">
          <h2 className="sr-only" id="how">
            How it works
          </h2>
          <ol className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
            {steps.map((step, index) => (
              <li
                className="flex flex-col gap-1 border-t-2 border-mark pt-4"
                key={step.title}
              >
                <h3 className="text-base">
                  {index + 1}. {step.title}
                </h3>
                <p className="text-pretty text-muted-foreground">{step.text}</p>
              </li>
            ))}
          </ol>
        </section>
      </div>
    </PublicPage>
  )
}
