import { redirect } from "next/navigation"

/** An address from before the workspace was reordered. */
export default function MovedPage() {
  redirect("/my-store")
}
