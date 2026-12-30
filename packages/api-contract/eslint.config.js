import { config } from "@workspace/eslint-config/base"

/** @type {import("eslint").Linter.Config[]} */
export default [
  ...config,
  // The suite does not run through Turborepo, so its settings cannot go stale.
  { rules: { "turbo/no-undeclared-env-vars": "off" } },
]
