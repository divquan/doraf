import type { Target } from "../target.ts"
import { go } from "./go.ts"
import { nest } from "./nest.ts"

const targets: Record<string, Target> = { go, nest }

export function selectedTarget(): Target {
  const name = process.env.CONTRACT_TARGET ?? "nest"
  const target = targets[name]
  if (!target) {
    throw new Error(
      `Unknown CONTRACT_TARGET ${name}; use ${Object.keys(targets).join(", ")}`
    )
  }
  return target
}
