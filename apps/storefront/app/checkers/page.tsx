import type { Metadata } from "next"

import { Alert } from "@workspace/ui/components/alert"
import { Tick } from "@workspace/ui/components/brand"
import { Card } from "@workspace/ui/components/card"

import { checkerProducts } from "@/components/content"
import { PublicPage, PublicTitle } from "@/components/public-page"

export const metadata: Metadata = {
  title: "Which checker do I need?",
  description:
    "Which checker covers BECE, WASSCE School, WASSCE Private, ABCE and GBCE results.",
}

export default function CheckersPage() {
  return (
    <PublicPage>
      <div className="flex flex-col gap-8">
        <PublicTitle title="Which checker do I need?">
          Find your examination. Each checker works for every examination year.
        </PublicTitle>
        <div className="grid gap-4 md:grid-cols-3">
          {checkerProducts.map((product) => (
            <Card key={product.name}>
              <h2 className="text-lg">{product.name}</h2>
              <ul className="flex flex-col gap-3">
                {product.covers.map((cover) => (
                  <li className="flex items-center gap-2" key={cover}>
                    <Tick />
                    {cover}
                  </li>
                ))}
              </ul>
            </Card>
          ))}
        </div>
        <Alert title="Before you buy">
          One checker checks one candidate, for one examination year, up to
          three times. It cannot be moved to someone else after its first use.
          Checkers are sold by our agents: ask yours for their store link.
        </Alert>
      </div>
    </PublicPage>
  )
}
