import type { Metadata } from "next"
import Link from "next/link"

import { Alert } from "@workspace/ui/components/alert"

import { AuthPage } from "@/components/auth-page"
import { PasskeyLogin } from "@/components/passkey-login"

export const metadata: Metadata = { title: "Sign in" }

export default async function LoginPage({ searchParams }: PageProps<"/login">) {
  const { enrolled } = await searchParams

  return (
    <AuthPage
      description="Use the passkey you set up for this account: your fingerprint, face, screen lock or security key."
      footer={
        <>
          Were you invited?{" "}
          <Link className="text-link text-foreground" href="/enroll">
            Set up your passkey
          </Link>
        </>
      }
      title="Dashchecker administration"
    >
      {enrolled ? (
        <Alert variant="success">
          Your passkey is ready. Sign in with it now.
        </Alert>
      ) : null}
      <PasskeyLogin />
    </AuthPage>
  )
}
