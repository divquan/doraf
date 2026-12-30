import { money } from "@workspace/ui/lib/format"

/** The limits of `docs/flows/agent-withdrawal.md`, in pesewas. The API checks them too. */
export const WITHDRAWAL_FEE = 100n
export const SMALLEST_WITHDRAWAL = 1_000n
export const LARGEST_WITHDRAWAL = 5_000_000n
/** What must be available before a withdrawal is possible at all. */
export const SMALLEST_DEBIT = SMALLEST_WITHDRAWAL + WITHDRAWAL_FEE

export const withdrawalMinimum = `You can withdraw from ${money(SMALLEST_WITHDRAWAL)}, plus a ${money(WITHDRAWAL_FEE)} fee.`
