import { createHmac } from "node:crypto"
import {
  createServer,
  type IncomingMessage,
  type ServerResponse,
} from "node:http"
import type { AddressInfo } from "node:net"
import { PAYSTACK_SECRET_KEY } from "./keys.ts"

export interface ProviderRoutes {
  paystack: string
  hubtel: string
  loops: string
}

export interface ProviderRequest {
  method: string
  path: string
  headers: Record<string, string>
  body: unknown
}

interface Reply {
  status: number
  body: unknown
}

/** `drop` closes the connection, so the caller cannot know the outcome. */
type Override = Reply | "drop" | ((request: ProviderRequest) => Promise<void>)

/** Paystack, Hubtel, and Loops on one local port. */
export class FakeProviders {
  readonly paystack = new FakePaystack()
  readonly hubtel = new FakeHubtel()
  readonly loops = new FakeLoops()
  private readonly server = createServer((request, response) => {
    void this.handle(request, response)
  })

  async start(): Promise<ProviderRoutes> {
    await new Promise<void>((resolve) =>
      this.server.listen(0, "127.0.0.1", resolve)
    )
    const { port } = this.server.address() as AddressInfo
    const base = `http://127.0.0.1:${port}`
    return {
      paystack: `${base}/paystack`,
      hubtel: `${base}/hubtel`,
      loops: `${base}/loops`,
    }
  }

  async stop(): Promise<void> {
    this.server.closeAllConnections()
    await new Promise((resolve) => this.server.close(resolve))
  }

  private async handle(incoming: IncomingMessage, response: ServerResponse) {
    const chunks: Buffer[] = []
    for await (const chunk of incoming) chunks.push(chunk as Buffer)
    const text = Buffer.concat(chunks).toString("utf8")
    const [, name, path] = /^\/(\w+)(\/?.*)$/.exec(incoming.url ?? "") ?? []
    const provider =
      name === "paystack"
        ? this.paystack
        : name === "hubtel"
          ? this.hubtel
          : this.loops
    const reply = await provider.receive({
      method: incoming.method ?? "GET",
      path: path || "/",
      headers: incoming.headers as Record<string, string>,
      body: text ? (JSON.parse(text) as unknown) : null,
    })
    if (reply === "drop") {
      incoming.socket.destroy()
      return
    }
    response.writeHead(reply.status, { "content-type": "application/json" })
    response.end(JSON.stringify(reply.body))
  }
}

abstract class FakeProvider {
  readonly requests: ProviderRequest[] = []
  private readonly overrides: Array<{ matches: string; with: Override }> = []

  /** Replaces the next reply to a request such as `POST /refund`. */
  once(matches: string, override: Override): void {
    this.overrides.push({ matches, with: override })
  }

  sent(matches: string): ProviderRequest[] {
    return this.requests.filter((request) => describe(request, matches))
  }

  async receive(request: ProviderRequest): Promise<Reply | "drop"> {
    this.requests.push(request)
    const index = this.overrides.findIndex((override) =>
      describe(request, override.matches)
    )
    if (index >= 0) {
      const [override] = this.overrides.splice(index, 1)
      if (typeof override!.with !== "function") return override!.with
      await override!.with(request)
    }
    return this.reply(request)
  }

  protected abstract reply(request: ProviderRequest): Reply
}

function describe(request: ProviderRequest, matches: string): boolean {
  return `${request.method} ${request.path}`.startsWith(matches)
}

interface Transaction {
  id: number
  reference: string
  amount: number
  currency: string
  status: string
}

interface Refund {
  id: number
  transaction_reference: string
  amount: number
  currency: string
  merchant_note: string
  status: string
}

interface Transfer {
  reference: string
  transfer_code: string
  amount: number
  currency: string
  status: string
}

export class FakePaystack extends FakeProvider {
  readonly transactions = new Map<string, Transaction>()
  readonly refunds: Refund[] = []
  readonly transfers = new Map<string, Transfer>()
  /** Status given to new transfers and refunds. */
  nextTransferStatus = "pending"
  nextRefundStatus = "pending"
  /** The registered name of every Mobile Money account. */
  accountName = "AMA MENSAH"
  private nextId = 1000

  transaction(reference: string): Transaction {
    const found = this.transactions.get(reference)
    if (!found) throw new Error(`Paystack never saw ${reference}`)
    return found
  }

  transfer(reference: string): Transfer {
    const found = this.transfers.get(reference)
    if (!found) throw new Error(`Paystack never saw transfer ${reference}`)
    return found
  }

  /** The body and signature Paystack would send for this event. */
  webhook(event: string, data: object): { body: string; signature: string } {
    const body = JSON.stringify({ event, data })
    return { body, signature: this.sign(body) }
  }

  sign(body: string): string {
    return createHmac("sha512", PAYSTACK_SECRET_KEY).update(body).digest("hex")
  }

  protected reply({ method, path, body }: ProviderRequest): Reply {
    const url = new URL(path, "http://paystack")
    const input = (body ?? {}) as Record<string, string>
    const route = `${method} ${url.pathname}`
    const last = decodeURIComponent(url.pathname.split("/").pop() ?? "")

    if (route === "POST /transaction/initialize") {
      this.transactions.set(input.reference!, {
        id: this.nextId++,
        reference: input.reference!,
        amount: Number(input.amount),
        currency: input.currency!,
        status: "ongoing",
      })
      return ok("Authorization URL created", {
        authorization_url: `https://checkout.contract.test/${input.reference}`,
        access_code: "contract-access-code",
        reference: input.reference,
      })
    }
    if (route.startsWith("GET /transaction/verify/")) {
      const transaction = this.transactions.get(last)
      if (!transaction) {
        return failed(400, "Transaction reference not found.")
      }
      return ok("Verification successful", {
        ...transaction,
        gateway_response:
          transaction.status === "success" ? "Approved" : "Pending",
      })
    }
    if (route === "POST /refund") {
      const refund = {
        id: this.nextId++,
        transaction_reference: input.transaction!,
        amount: Number(input.amount),
        currency: input.currency!,
        merchant_note: input.merchant_note!,
        status: this.nextRefundStatus,
      }
      this.refunds.push(refund)
      return ok("Refund has been queued for processing", refund)
    }
    if (route === "GET /refund") {
      const wanted = url.searchParams.get("transaction")
      const matching = this.refunds.filter(
        (refund) =>
          refund.transaction_reference === wanted ||
          String(
            this.transactions.get(refund.transaction_reference)?.id ?? ""
          ) === wanted
      )
      return ok("Refunds retrieved", matching)
    }
    if (route.startsWith("GET /refund/")) {
      const refund = this.refunds.find(({ id }) => String(id) === last)
      return refund
        ? ok("Refund retrieved", refund)
        : failed(404, "Refund not found")
    }
    if (route === "GET /bank/resolve") {
      const account = url.searchParams.get("account_number")!
      if (account.endsWith("0000")) {
        return failed(422, "Could not resolve account name.")
      }
      return ok("Account number resolved", {
        account_number: account,
        account_name: this.accountName,
      })
    }
    if (route === "POST /transferrecipient") {
      return ok("Transfer recipient created", {
        recipient_code: `RCP_${this.nextId++}`,
      })
    }
    if (route === "POST /transfer") {
      const transfer = {
        reference: input.reference!,
        transfer_code: `TRF_${this.nextId++}`,
        amount: Number(input.amount),
        currency: input.currency!,
        status: this.nextTransferStatus,
      }
      this.transfers.set(transfer.reference, transfer)
      return ok("Transfer queued", transfer)
    }
    if (route.startsWith("GET /transfer/verify/")) {
      const transfer = this.transfers.get(last)
      return transfer
        ? ok("Transfer retrieved", transfer)
        : failed(404, "Transfer not found")
    }
    if (route === "POST /transfer/finalize_transfer") {
      const transfer = [...this.transfers.values()].find(
        ({ transfer_code }) => transfer_code === input.transfer_code
      )
      if (!transfer) return failed(404, "Transfer not found")
      if (input.otp !== "123456") return failed(400, "OTP is invalid")
      transfer.status = "success"
      return ok("Transfer has been finalized", transfer)
    }
    return failed(404, `Not implemented by the fake: ${route}`)
  }
}

export class FakeHubtel extends FakeProvider {
  /** Messages sent to a number, oldest first, in 233XXXXXXXXX form. */
  messagesTo(phone: string): string[] {
    const to = phone.replace(/^0/, "233")
    return this.requests
      .map((request) => request.body as { To: string; Content: string })
      .filter((body) => body.To === to)
      .map((body) => body.Content)
  }

  latestCode(phone: string): string {
    const code = this.codes(phone).at(-1)
    if (!code) throw new Error(`No code was sent to ${phone}`)
    return code
  }

  codes(phone: string): string[] {
    return this.messagesTo(phone).flatMap(
      (content) => /verification code is (\d{6})/.exec(content)?.[1] ?? []
    )
  }

  protected reply(): Reply {
    return {
      status: 200,
      body: { Status: 0, MessageId: `hubtel-${this.requests.length}` },
    }
  }
}

export class FakeLoops extends FakeProvider {
  protected reply(): Reply {
    return {
      status: 200,
      body: { success: true, id: `loops-${this.requests.length}` },
    }
  }
}

function ok(message: string, data: unknown): Reply {
  return { status: 200, body: { status: true, message, data } }
}

export function failed(status: number, message: string): Reply {
  return { status, body: { status: false, message } }
}
