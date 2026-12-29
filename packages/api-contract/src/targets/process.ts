import { spawn, type ChildProcess } from "node:child_process"
import type { WriteStream } from "node:fs"
import { createServer, type AddressInfo } from "node:net"
import { tmpdir } from "node:os"

/** Nothing is inherited, so a developer's own settings cannot leak in. */
export function baseEnvironment(): Record<string, string> {
  return { PATH: process.env.PATH ?? "", HOME: process.env.HOME ?? "" }
}

export function launch(
  command: string,
  args: string[],
  env: Record<string, string>,
  log: WriteStream
): ChildProcess {
  // The working directory has no .env file, so only `env` configures the API.
  const child = spawn(command, args, {
    cwd: tmpdir(),
    env,
    stdio: ["ignore", "pipe", "pipe"],
  })
  child.stdout.pipe(log, { end: false })
  child.stderr.pipe(log, { end: false })
  return child
}

export async function ready(url: string, child: ChildProcess, logFile: string) {
  for (let waited = 0; waited < 30_000; waited += 100) {
    if (child.exitCode !== null) break
    const answered = await fetch(url).then(
      () => true,
      () => false
    )
    if (answered) return
    await new Promise((resolve) => setTimeout(resolve, 100))
  }
  throw new Error(`The API did not start. See ${logFile}`)
}

export async function stopProcess(child: ChildProcess): Promise<void> {
  if (child.exitCode !== null) return
  const exited = new Promise((resolve) => child.once("exit", resolve))
  child.kill("SIGTERM")
  const timer = setTimeout(() => child.kill("SIGKILL"), 5_000)
  await exited
  clearTimeout(timer)
}

/** Holds every port open until all are chosen, so none is given out twice. */
export async function freePorts(count: number): Promise<number[]> {
  const servers = await Promise.all(
    Array.from({ length: count }, async () => {
      const server = createServer()
      await new Promise<void>((resolve) =>
        server.listen(0, "127.0.0.1", resolve)
      )
      return server
    })
  )
  const ports = servers.map((server) => (server.address() as AddressInfo).port)
  await Promise.all(
    servers.map((server) => new Promise((resolve) => server.close(resolve)))
  )
  return ports
}
