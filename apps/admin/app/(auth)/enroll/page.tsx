import type { Metadata } from "next"
import Link from "next/link"

import { AuthPage } from "@/components/auth-page"
import { PasskeyEnrollment } from "@/components/passkey-enrollment"

export const metadata: Metadata = { title: "Set up your passkey" }

export default function EnrollPage() {
  return (
    <AuthPage
      description="An administrator gave you an invitation code. It works once, and only for a short time."
      footer={
        <>
          Already set up?{" "}
          <Link className="text-link text-foreground" href="/login">
            Sign in
          </Link>
        </>
      }
      title="Set up your passkey"
    >
      <PasskeyEnrollment />
    </AuthPage>
  )
}
