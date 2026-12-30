import type { Metadata } from "next"

import { BuyerRecoveryFlow } from "@/components/buyer-recovery-flow"
import { PublicFooter } from "@/components/public-footer"
import { PublicHeader } from "@/components/public-header"

export const metadata: Metadata = {
  title: "See my codes",
  description: "Get the serial number and PIN of a checker you paid for.",
}

export default function RecoverPage() {
  return (
    <div className="flex min-h-svh flex-col">
      <PublicHeader />
      <main className="mx-auto w-full max-w-lg flex-1 px-4 py-12">
        <BuyerRecoveryFlow />
      </main>
      <PublicFooter />
    </div>
  )
}
