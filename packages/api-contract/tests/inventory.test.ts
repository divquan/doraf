import assert from "node:assert/strict"
import { test } from "node:test"
import { readVoucher, voucherFingerprint } from "../src/storage.ts"
import {
  accepted,
  NO_ID,
  testFinish,
  testKnownProblem,
  useWorld,
  type Administrator,
} from "../src/world.ts"

const world = useWorld("inventory")

let administrator: Administrator
let support: Administrator
let productId: string

test("sets up staff", async () => {
  administrator = await world.administrator()
  support = await world.support(administrator)
  productId = await world.productId("WASSCE")
})

test("imports vouchers", async () => {
  const { token } = administrator
  const preview = "/v1/admin/inventory/imports/preview"
  const entries = [
    { serialNumber: "ABC0000001", pin: "012345678901" },
    { serialNumber: "abc0000002", pin: "112345678901" },
  ]
  entries.forEach(({ pin }) => world.secrets.add(pin))
  world.check(
    "preview",
    await world.api.post(preview, { productId, entries }, { token })
  )
  world.check(
    "preview with bad rows",
    await world.api.post(
      preview,
      {
        productId,
        entries: [
          entries[0],
          { serialNumber: "abc0000001", pin: "999999999999" },
          { serialNumber: "ABC0000003", pin: entries[0]!.pin },
          { serialNumber: "", pin: "12" },
        ],
      },
      { token }
    )
  )
  world.check(
    "preview with no rows",
    await world.api.post(preview, { productId, entries: [] }, { token })
  )
  world.check(
    "preview with malformed rows",
    await world.api.post(
      preview,
      {
        productId,
        entries: [
          { serialNumber: 5, pin: "1".repeat(65), extra: true },
          { serialNumber: "A".repeat(129) },
          "ABC0000001",
        ],
      },
      { token }
    )
  )
  world.check(
    "preview with rows that are not a list",
    await world.api.post(preview, { productId, entries: "A1" }, { token })
  )
  world.check(
    "preview with every kind of bad value",
    await world.api.post(
      preview,
      {
        productId,
        entries: [
          { serialNumber: "  ", pin: "  " },
          { serialNumber: "A-1", pin: "12345678901a" },
          { serialNumber: "B".repeat(65), pin: "1234567890123" },
          { serialNumber: " C1 ", pin: " 000000000001 " },
          { serialNumber: "c1", pin: "000000000001" },
        ],
      },
      { token }
    )
  )
  world.check(
    "preview for an unknown product",
    await world.api.post(preview, { productId: NO_ID, entries }, { token })
  )
  world.check("preview without a session", await world.api.post(preview, {}))

  const path = "/v1/admin/inventory/imports"
  const batch = {
    productId,
    vendorName: "First Vendor",
    vendorReference: "INV-1",
    acquisitionDate: "2026-02-28",
    unitAcquisitionCostMinor: "850",
    reason: "February stock",
    entries,
  }
  const { batchId } = world.check(
    "import",
    await world.api.post(path, batch, { token })
  ).body
  world.check(
    "import the same vouchers again",
    await world.api.post(
      path,
      { ...batch, vendorReference: "INV-2" },
      { token }
    )
  )
  world.check(
    "import for an unknown product",
    await world.api.post(path, { ...batch, productId: NO_ID }, { token })
  )
  world.check(
    "import with a bad date and cost",
    await world.api.post(
      path,
      {
        ...batch,
        acquisitionDate: "28/02/2026",
        unitAcquisitionCostMinor: 1.5,
      },
      { token }
    )
  )
  world.check("import nothing", await world.api.post(path, {}, { token }))
  world.check(
    "import with blank details",
    await world.api.post(
      path,
      {
        ...batch,
        vendorName: "   ",
        vendorReference: "R".repeat(161),
        acquisitionDate: "2026-02-30",
        unitAcquisitionCostMinor: "1".repeat(19),
        reason: "No",
      },
      { token }
    )
  )
  world.check(
    "import as support",
    await world.api.post(path, batch, { token: support.token })
  )

  world.check(
    "inventory",
    await world.api.get("/v1/admin/inventory", { token })
  )
  world.check(
    "inventory without a session",
    await world.api.get("/v1/admin/inventory")
  )
  const batchPath = `/v1/admin/inventory/batches/${batchId}`
  const batchView = await world.api.get(batchPath, { token })
  // Vouchers imported together have no fixed order.
  batchView.body.vouchers.sort(
    (left: { serialMask: string }, right: { serialMask: string }) =>
      left.serialMask.localeCompare(right.serialMask)
  )
  world.check("batch", batchView)
  world.check(
    "batch that does not exist",
    await world.api.get(`/v1/admin/inventory/batches/${NO_ID}`, { token })
  )
  world.checkValue(
    "inventory events",
    await world.db.query(
      `SELECT event_type, count(*)::int AS count FROM inventory_event
       GROUP BY 1 ORDER BY 1`
    )
  )
})

test("tidies what it stores", async () => {
  const { token } = administrator
  const entries = [{ serialNumber: " xy ", pin: " 000000000042 " }]
  const { batchId } = accepted(
    await world.api.post(
      "/v1/admin/inventory/imports",
      {
        productId,
        vendorName: "  Second Vendor ",
        vendorReference: " INV-3 ",
        acquisitionDate: "2026-03-01",
        unitAcquisitionCostMinor: "000",
        reason: "  March stock ",
        entries,
      },
      { token }
    )
  ).body
  world.checkValue(
    "stored batch",
    await world.db.query(
      `SELECT vendor_name, vendor_reference, acquisition_date::text, currency,
         unit_acquisition_cost_minor, source_row_count, accepted_row_count,
         kms_key_version, crypto_version, uploaded_by_actor_id,
         octet_length(encrypted_data_key) AS key_length
       FROM inventory_batch WHERE id = $1`,
      [batchId]
    )
  )
  world.checkValue(
    "stored voucher",
    await world.db.query(
      `SELECT v.serial_mask, v.pin_mask, v.serial_key_version, v.pin_key_version,
         v.crypto_version, v.availability, v.version, e.event_type,
         e.previous_availability, e.resulting_availability, e.source_type,
         e.source_id = v.batch_id::text AS from_batch, e.actor_id,
         e.safe_metadata
       FROM voucher v JOIN inventory_event e ON e.voucher_id = v.id
       WHERE v.batch_id = $1`,
      [batchId]
    )
  )
  world.checkValue(
    "import audit trail",
    await world.db.query(
      `SELECT actor_internal_user_id, actor_role, action, entity_type,
         entity_id, reason, authentication_strength, safe_metadata
       FROM audit_event WHERE entity_type = 'INVENTORY_BATCH'
       ORDER BY created_at`
    )
  )
})

test("encrypts vouchers in the shared format", async () => {
  const rows = await storedVouchers()
  assert.deepEqual(
    rows.map(readVoucher).sort((a, b) => a.pin.localeCompare(b.pin)),
    [
      { serialNumber: "xy", pin: "000000000042" },
      { serialNumber: "ABC0000001", pin: "012345678901" },
      { serialNumber: "abc0000002", pin: "112345678901" },
    ]
  )
  for (const row of rows) {
    const { serialNumber, pin } = readVoucher(row)
    assert.deepEqual(
      [row.serial_fingerprint, row.pin_fingerprint],
      [
        voucherFingerprint("serial", serialNumber.toUpperCase()),
        voucherFingerprint("pin", pin),
      ]
    )
  }
  const nonces = rows.flatMap((row) => [row.serial_nonce, row.pin_nonce])
  assert.equal(new Set(nonces.map(String)).size, rows.length * 2)
})

test("imports the same vouchers once when sent together", async () => {
  const entries = numbered("RACE", "5", 40)
  const responses = await Promise.all(
    Array.from({ length: 6 }, (_, index) =>
      world.api.post(
        "/v1/admin/inventory/imports",
        // Each copy is in another order, so that they can block each other.
        importOf(index % 2 ? entries : entries.toReversed()),
        { token: administrator.token }
      )
    )
  )
  const statuses = responses.map(({ status }) => status)
  assert.equal(statuses.filter((status) => status === 201).length, 1)
  assert.deepEqual(
    statuses.filter((status) => ![201, 400, 409].includes(status)),
    []
  )
  for (const { status, body } of responses) {
    if (status === 409) assert.equal(body.code, "INVENTORY_DUPLICATE_CONFLICT")
  }
  assert.equal((await storedVouchers()).length, 3 + entries.length)
})

testKnownProblem(world, 15, "imports a large batch", async () => {
  const { status, body } = await world.api.post(
    "/v1/admin/inventory/imports",
    importOf(numbered("LARGE", "6", 5000)),
    { token: administrator.token }
  )
  assert.equal(status, 201, JSON.stringify(body))
  assert.equal(body.importedVoucherCount, 5000)
})

function numbered(serial: string, pin: string, count: number) {
  return Array.from({ length: count }, (_, index) => ({
    serialNumber: `${serial}${index}`,
    pin: `${pin}${String(index).padStart(11, "0")}`,
  }))
}

function importOf(entries: object[]) {
  return {
    productId,
    vendorName: "Third Vendor",
    vendorReference: "INV-4",
    acquisitionDate: "2026-03-02",
    unitAcquisitionCostMinor: "900",
    reason: "More stock",
    entries,
  }
}

function storedVouchers() {
  return world.db.query<Parameters<typeof readVoucher>[0]>(
    `SELECT v.*, b.encrypted_data_key FROM voucher v
     JOIN inventory_batch b ON b.id = v.batch_id`
  )
}

testFinish(world)
