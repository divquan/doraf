import { permanentRedirect } from "next/navigation"

// The home page says the same thing once. Old links still land on it.
export default function BecomeAnAgentPage() {
  permanentRedirect("/")
}
