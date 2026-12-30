import { createHash } from "node:crypto"

export const RELYING_PARTY = {
  id: "admin.contract.test",
  origin: "https://admin.contract.test",
}

export const STOREFRONT_URL = "https://contract.test"

/** Throwaway keys. Deriving them keeps masks and fixtures repeatable. */
function key(name: string): string {
  return createHash("sha256")
    .update(`dashchecker-contract-suite:${name}`)
    .digest("base64")
}

export const CRYPTO_KEYS = Object.fromEntries(
  [
    "VOUCHER_MASTER",
    "VOUCHER_FINGERPRINT",
    "SESSION_FINGERPRINT",
    "INTERNAL_ENROLLMENT_FINGERPRINT",
    "AGENT_PHONE_ENCRYPTION",
    "AGENT_PHONE_FINGERPRINT",
    "OTP_FINGERPRINT",
    "ORDER_CONTACT_ENCRYPTION",
    "ORDER_CONTACT_FINGERPRINT",
  ].map((name) => [`${name}_KEY_BASE64`, key(name)])
)

/** Looks like a live key because production mode requires that shape. */
export const PAYSTACK_SECRET_KEY = ["sk", "live", "contract-suite-only"].join(
  "_"
)

export const HUBTEL = {
  clientId: "contract-hubtel-id",
  clientSecret: "contract-hubtel-secret",
  senderId: "Dashchecker",
  url: "https://hubtel.contract.test/send",
}

export const LOOPS = {
  apiKey: "contract-loops-key",
  transactionalId: "contract-loops-template",
}
