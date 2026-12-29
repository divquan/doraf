import type { ProviderRoutes } from "./providers.ts"

/** The jobs that keep state correct when immediate processing was missed. */
export type JobName =
  | "outbox-repair"
  | "payment-initialization"
  | "payment-reconciliation"
  | "refund-reconciliation"
  | "withdrawal-reconciliation"
  | "lease-recovery"
  | "invariant-audit"

export interface StartOptions {
  databaseUrl: string
  /** Where the fake Paystack, Hubtel, and Loops servers listen. */
  providers: ProviderRoutes
  /** Files the target writes its output to; scanned for leaked secrets. */
  logFile: string
}

export interface RunningApi {
  url: string
  /**
   * The outbox task endpoint, for targets that expose one. It disappears when
   * the outbox moves inside the API process.
   */
  outboxTask: { url: string; audience: string; token: string } | null
  runJob(name: JobName): Promise<void>
  bootstrapAdministrator(displayName: string): Promise<{
    userId: string
    enrollmentToken: string
  }>
  stop(): Promise<void>
}

/** One implementation of the API. The tests know nothing else about it. */
export interface Target {
  name: string
  /** Creates the schema and seed data in an empty database. */
  prepareDatabase(databaseUrl: string): Promise<void>
  start(options: StartOptions): Promise<RunningApi>
  /** Headers that make a direct caller appear at this address. */
  directCallerHeaders(ip: string): Record<string, string>
  /** What a web app sends today when a buyer at this address uses it. */
  webAppHeaders(ip: string): Record<string, string>
  /**
   * Problem numbers from plans/005-rewrite-api-in-go.md that this target still
   * has. A listed problem that no longer reproduces fails the run.
   */
  knownProblems: ReadonlySet<number>
}
