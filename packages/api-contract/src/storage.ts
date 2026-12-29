import { createDecipheriv, createHmac } from "node:crypto"
import { CRYPTO_KEYS } from "./keys.ts"

/*
 * A second implementation of how data is protected at rest. Existing vouchers
 * and phone numbers must stay readable, so every API has to store them this way.
 */

const key = (name: string) =>
  Buffer.from(CRYPTO_KEYS[`${name}_KEY_BASE64`]!, "base64")

interface StoredVoucher {
  id: string
  product_id: string
  batch_id: string
  crypto_version: number
  encrypted_data_key: Buffer
  serial_ciphertext: Buffer
  serial_nonce: Buffer
  serial_auth_tag: Buffer
  serial_fingerprint: Buffer
  pin_ciphertext: Buffer
  pin_nonce: Buffer
  pin_auth_tag: Buffer
  pin_fingerprint: Buffer
}

export function readVoucher(row: StoredVoucher) {
  const dataKey = openPacked(
    row.encrypted_data_key,
    key("VOUCHER_MASTER"),
    "dashchecker:voucher-batch-key:v1"
  )
  const field = (name: "serial" | "pin") =>
    open(
      row[`${name}_ciphertext`],
      row[`${name}_nonce`],
      row[`${name}_auth_tag`],
      dataKey,
      `dashchecker:voucher:${row.id}:${row.product_id}:${row.batch_id}:${name}:v${row.crypto_version}`
    ).toString("utf8")
  return { serialNumber: field("serial"), pin: field("pin") }
}

export function voucherFingerprint(field: "serial" | "pin", value: string) {
  return fingerprint(
    "VOUCHER_FINGERPRINT",
    `dashchecker:voucher:${field}:v1`,
    value
  )
}

export function readAgentPhone(stored: Buffer): string {
  return openPacked(
    stored,
    key("AGENT_PHONE_ENCRYPTION"),
    "dashchecker:agent-phone:v1"
  ).toString("utf8")
}

export function agentPhoneFingerprint(phone: string): Buffer {
  return fingerprint(
    "AGENT_PHONE_FINGERPRINT",
    "dashchecker:agent-phone:v1",
    phone
  )
}

type ContactPurpose = "phone:delivery" | "email:delivery" | "email:synthetic"

export function readOrderContact(
  stored: Buffer,
  purpose: ContactPurpose
): string {
  return openPacked(
    stored,
    key("ORDER_CONTACT_ENCRYPTION"),
    `dashchecker:order-contact:${purpose}:v1`
  ).toString("utf8")
}

export function orderContactFingerprint(
  purpose: ContactPurpose,
  value: string
): Buffer {
  return fingerprint(
    "ORDER_CONTACT_FINGERPRINT",
    `dashchecker:order-contact:${purpose}:v1`,
    value
  )
}

function fingerprint(name: string, context: string, value: string): Buffer {
  return createHmac("sha256", key(name)).update(`${context}\0${value}`).digest()
}

/** Nonce (12 bytes), authentication tag (16), then ciphertext. */
function openPacked(packed: Buffer, secret: Buffer, context: string): Buffer {
  return open(
    packed.subarray(28),
    packed.subarray(0, 12),
    packed.subarray(12, 28),
    secret,
    context
  )
}

function open(
  ciphertext: Buffer,
  nonce: Buffer,
  tag: Buffer,
  secret: Buffer,
  context: string
): Buffer {
  const decipher = createDecipheriv("aes-256-gcm", secret, nonce)
  decipher.setAAD(Buffer.from(context))
  decipher.setAuthTag(tag)
  return Buffer.concat([decipher.update(ciphertext), decipher.final()])
}
