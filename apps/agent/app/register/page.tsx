import type { Metadata } from "next"

import { AuthFlow } from "@/components/auth-flow"

export const metadata: Metadata = { title: "Open your store" }

export default function RegisterPage() {
  return <AuthFlow mode="register" />
}
