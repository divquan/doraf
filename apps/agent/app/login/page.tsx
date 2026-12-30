import type { Metadata } from "next"
import { redirect } from "next/navigation"

import { AuthFlow } from "@/components/auth-flow"
import { apiRequest } from "@/lib/agent-api"

export const metadata: Metadata = { title: "Sign in" }

export default async function LoginPage() {
  let signedIn = false
  try {
    signedIn = (await apiRequest("/agent-auth/session", {}, true)).ok
  } catch {
    // Show the form, so that an API that is briefly away does not make a
    // redirect loop or stop the person from trying again.
  }
  if (signedIn) redirect("/dashboard")

  return <AuthFlow mode="login" />
}
