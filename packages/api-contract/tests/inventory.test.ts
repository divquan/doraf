import { test } from "node:test"
import {
  NO_ID,
  testFinish,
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

testFinish(world)
