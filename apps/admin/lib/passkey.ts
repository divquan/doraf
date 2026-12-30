import { messageOf } from "@workspace/ui/lib/request"

/** What went wrong with a passkey, in words. Browsers only say "NotAllowed". */
export function passkeyProblem(cause: unknown): string {
  const name = cause instanceof Error ? cause.name : ""
  if (name === "NotAllowedError" || name === "AbortError")
    return "Your device did not confirm it was you. Try again."
  if (name === "InvalidStateError")
    return "This device already has a passkey for this account. Sign in with it."
  return messageOf(cause)
}
