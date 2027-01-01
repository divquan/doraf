import { redirect } from "next/navigation"

/** Links to this page are out there. Signing in also opens a store. */
export default function RegisterPage() {
  redirect("/login")
}
