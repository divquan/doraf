import { randomBytes } from "node:crypto"
import pg from "pg"

const TEMPLATE = "contract_template"

/** Matches apps/api/compose.test.yml. */
export const SERVER_URL =
  process.env.CONTRACT_DATABASE_URL ??
  "postgresql://dashchecker_test:dashchecker_test@127.0.0.1:55434/postgres"

function databaseUrl(name: string): string {
  const url = new URL(SERVER_URL)
  url.pathname = `/${name}`
  return url.toString()
}

async function onServer(statements: string[]): Promise<void> {
  const client = new pg.Client({ connectionString: SERVER_URL })
  await client.connect()
  try {
    // PostgreSQL refuses to copy a template twice at once.
    await client.query("SELECT pg_advisory_lock(5005)")
    for (const statement of statements) await client.query(statement)
  } finally {
    await client.end()
  }
}

/** Creates the migrated and seeded database that every test file copies. */
export async function createTemplate(
  prepare: (databaseUrl: string) => Promise<void>
): Promise<void> {
  await removeLeftovers()
  await onServer([`CREATE DATABASE ${TEMPLATE}`])
  await prepare(databaseUrl(TEMPLATE))
}

/** Drops the template, and whatever an interrupted run left behind. */
export async function removeLeftovers(): Promise<void> {
  const client = new pg.Client({ connectionString: SERVER_URL })
  await client.connect()
  const { rows } = await client.query<{ datname: string }>(
    "SELECT datname FROM pg_database WHERE datname ~ '^contract_[a-z0-9]+$'"
  )
  await client.end()
  await onServer(
    rows.map(({ datname }) => `DROP DATABASE IF EXISTS ${datname} WITH (FORCE)`)
  )
}

export class TestDatabase {
  private constructor(
    private readonly name: string,
    readonly url: string,
    private readonly pool: pg.Pool
  ) {}

  static async create(): Promise<TestDatabase> {
    const name = `contract_${randomBytes(6).toString("hex")}`
    await onServer([`CREATE DATABASE ${name} TEMPLATE ${TEMPLATE}`])
    const url = databaseUrl(name)
    const pool = new pg.Pool({ connectionString: url, max: 3 })
    return new TestDatabase(name, url, pool)
  }

  async query<Row extends object = Record<string, unknown>>(
    text: string,
    values: unknown[] = []
  ): Promise<Row[]> {
    return (await this.pool.query(text, values)).rows as Row[]
  }

  /** The first column of the only row. */
  async value<Value = unknown>(
    text: string,
    values: unknown[] = []
  ): Promise<Value> {
    const rows = await this.query(text, values)
    if (rows.length !== 1) {
      throw new Error(`Expected one row, got ${rows.length}: ${text}`)
    }
    return Object.values(rows[0]!)[0] as Value
  }

  async drop(): Promise<void> {
    // Dropping cuts off connections that the server has not finished closing.
    this.pool.on("error", () => {})
    await this.pool.end()
    await onServer([`DROP DATABASE IF EXISTS ${this.name} WITH (FORCE)`])
  }
}
