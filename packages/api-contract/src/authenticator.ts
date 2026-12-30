import {
  createHash,
  generateKeyPairSync,
  randomBytes,
  sign,
  type KeyObject,
} from "node:crypto"

const USER_PRESENT = 0x01
const USER_VERIFIED = 0x04
const CREDENTIAL_INCLUDED = 0x40

/** A software passkey: ES256, user verified, no attestation. */
export class Passkey {
  readonly id = randomBytes(32)
  private readonly privateKey: KeyObject
  private readonly publicKey: { x: Buffer; y: Buffer }
  private counter = 0

  constructor(private readonly relyingParty: { id: string; origin: string }) {
    const pair = generateKeyPairSync("ec", { namedCurve: "P-256" })
    const jwk = pair.publicKey.export({ format: "jwk" })
    this.privateKey = pair.privateKey
    this.publicKey = {
      x: Buffer.from(jwk.x!, "base64url"),
      y: Buffer.from(jwk.y!, "base64url"),
    }
  }

  register(challenge: string, origin = this.relyingParty.origin): object {
    const length = Buffer.alloc(2)
    length.writeUInt16BE(this.id.length)
    const authenticatorData = Buffer.concat([
      this.header(USER_PRESENT | USER_VERIFIED | CREDENTIAL_INCLUDED),
      Buffer.alloc(16),
      length,
      this.id,
      this.coseKey(),
    ])
    return this.credential({
      clientDataJSON: this.clientData("webauthn.create", challenge, origin),
      attestationObject: Buffer.concat([
        Buffer.from([0xa3]),
        cborText("fmt"),
        cborText("none"),
        cborText("attStmt"),
        Buffer.from([0xa0]),
        cborText("authData"),
        cborBytes(authenticatorData),
      ]),
      transports: ["internal"],
    })
  }

  authenticate(challenge: string, origin = this.relyingParty.origin): object {
    this.counter += 1
    const authenticatorData = this.header(USER_PRESENT | USER_VERIFIED)
    const clientDataJSON = this.clientData("webauthn.get", challenge, origin)
    const signed = Buffer.concat([
      authenticatorData,
      createHash("sha256").update(clientDataJSON).digest(),
    ])
    return this.credential({
      clientDataJSON,
      authenticatorData,
      signature: sign("sha256", signed, this.privateKey),
    })
  }

  private header(flags: number): Buffer {
    const counter = Buffer.alloc(4)
    counter.writeUInt32BE(this.counter)
    return Buffer.concat([
      createHash("sha256").update(this.relyingParty.id).digest(),
      Buffer.from([flags]),
      counter,
    ])
  }

  private clientData(type: string, challenge: string, origin: string): Buffer {
    return Buffer.from(
      JSON.stringify({ type, challenge, origin, crossOrigin: false })
    )
  }

  /** COSE map: kty EC2, alg ES256, crv P-256, x, y. */
  private coseKey(): Buffer {
    return Buffer.concat([
      Buffer.from([0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21]),
      cborBytes(this.publicKey.x),
      Buffer.from([0x22]),
      cborBytes(this.publicKey.y),
    ])
  }

  private credential(response: Record<string, Buffer | string[]>): object {
    const id = this.id.toString("base64url")
    return {
      id,
      rawId: id,
      type: "public-key",
      clientExtensionResults: {},
      response: Object.fromEntries(
        Object.entries(response).map(([name, value]) => [
          name,
          Buffer.isBuffer(value) ? value.toString("base64url") : value,
        ])
      ),
    }
  }
}

function cborText(value: string): Buffer {
  return Buffer.concat([Buffer.from([0x60 + value.length]), Buffer.from(value)])
}

function cborBytes(value: Buffer): Buffer {
  const header =
    value.length < 256
      ? Buffer.from([0x58, value.length])
      : Buffer.from([0x59, value.length >> 8, value.length & 0xff])
  return Buffer.concat([header, value])
}
