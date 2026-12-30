// Every amount and every date in the three web apps goes through this file.

/**
 * Pesewas to cedis: 181140 or "181140" becomes "GH₵1,811.40". Text is accepted
 * because the API sends wallet amounts as strings; both are exact.
 */
export function money(
  minor: number | string | bigint,
  options: { sign?: boolean } = {}
): string {
  const text = String(minor).trim()
  if (!/^-?\d+$/.test(text)) throw new Error("Invalid pesewa amount")
  const value = BigInt(text)
  const absolute = value < 0n ? -value : value
  const cedis = (absolute / 100n).toLocaleString("en-US")
  const pesewas = (absolute % 100n).toString().padStart(2, "0")
  const sign = value < 0n ? "−" : options.sign && value > 0n ? "+" : ""
  return `${sign}GH₵${cedis}.${pesewas}`
}

function format(iso: string, options: Intl.DateTimeFormatOptions) {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat("en-GB", {
    timeZone: "Africa/Accra",
    ...options,
  }).format(date)
}

/** "29 Dec 2026, 14:05", in Accra. */
export function dateTime(iso: string): string {
  return format(iso, {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  })
}

/** "29 Dec 2026", in Accra. */
export function dateOnly(iso: string): string {
  return format(iso, { day: "numeric", month: "short", year: "numeric" })
}

const networks: Record<string, string> = {
  MTN: "MTN",
  TELECEL: "Telecel",
  AIRTELTIGO: "AirtelTigo",
}

/** The name people use for a network. A manual payout may have none. */
export function networkName(code: string): string {
  return networks[code] ?? "Outside Mobile Money"
}

/** "1 checker", "3 checkers". */
export function count(value: number, one: string, many = `${one}s`): string {
  return `${value.toLocaleString("en-US")} ${value === 1 ? one : many}`
}

/** "18", "18.5" and "1,800.00" in pesewas, or null for anything else. */
export function parseCedis(text: string): number | null {
  const match = /^(\d{1,7})(?:\.(\d{0,2}))?$/.exec(text.replace(/[,\s]/g, ""))
  if (!match) return null
  return Number(match[1]) * 100 + Number((match[2] ?? "").padEnd(2, "0"))
}

/** The value of a price field for an amount in pesewas. */
export function cedisText(minor: number | null): string {
  return minor === null ? "" : (minor / 100).toFixed(2)
}
