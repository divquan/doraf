/* global process */
// Fails when a screen steps off the design system: `pnpm design:check`.
// The rules are explained in docs/design/design-system.md.
import { readdirSync, readFileSync } from "node:fs"
import { join, relative } from "node:path"
import { fileURLToPath } from "node:url"

const root = fileURLToPath(new URL("../../../", import.meta.url))
const folders = [
  ...["admin", "agent", "storefront"].flatMap((app) => [
    `apps/${app}/app`,
    `apps/${app}/components`,
    `apps/${app}/lib`,
  ]),
  "packages/ui/src",
]

// 0, 4, 8, 12, 16, 24, 32 and 48 pixels.
const space = new Set(["0", "1", "2", "3", "4", "6", "8", "12", "auto", "px"])
const spacing =
  /^-?(?:p|px|py|pt|pb|pl|pr|m|mx|my|mt|mb|ml|mr|gap-x|gap-y|gap|space-x|space-y|scroll-mt|scroll-m|scroll-p)-(.+)$/
// Sizes and positions sit on the 4pt grid.
const sizing =
  /^-?(?:w|h|size|min-w|min-h|max-w|max-h|top|right|bottom|left|inset|inset-x|inset-y|basis|translate-x|translate-y)-(.+)$/

const choices = [
  [
    /^text-(\d*xl|xs|sm|base|lg)$/,
    ["xs", "sm", "base", "lg", "xl", "2xl", "3xl"],
  ],
  [
    /^rounded(?:-(?:[trbl]|[tb][lr]))?-(.+)$/,
    ["none", "sm", "md", "lg", "full"],
  ],
  [/^shadow-(.+)$/, ["none", "float", "modal"]],
  [/^font-(.+)$/, ["normal", "medium", "semibold", "sans", "mono"]],
]
const banned = [
  [
    /^(?:rounded|shadow|blur|backdrop-blur|drop-shadow)$/,
    "name a size from the scale",
  ],
  [
    /^(?:leading|tracking)-/,
    "line height and tracking belong to the text size",
  ],
  [/^uppercase$/, "write in sentence case"],
  [/^(?:bg-gradient|bg-linear|bg-radial|from|via)-/, "no gradients"],
  [/^(?:backdrop-)?blur-/, "no blur"],
  [
    /^(?:bg|text|border|ring|fill|stroke|outline|divide|decoration)-(?:white|black|slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)(?:-\d+)?(?:\/\d+)?$/,
    "use a colour token",
  ],
  [
    /^(?:bg|text|border)-(?:secondary|chart|sidebar)\b/,
    "this token was removed",
  ],
  [/^text-primary$/, "the accent is `mark`; plain text is `foreground`"],
]

/** Says what is wrong with one class, without its variants, or nothing. */
function problem(name) {
  if (/-\[|^\[[a-z-]+:/.test(name) && !name.startsWith("transition-[")) {
    return "arbitrary value"
  }
  const gap = spacing.exec(name)
  if (gap && !space.has(gap[1])) return "not a spacing step"
  const size = sizing.exec(name)
  if (size && /^\d+(\.\d+)?$/.test(size[1]) && size[1].includes(".")) {
    return "not on the 4pt grid"
  }
  for (const [pattern, allowed] of choices) {
    const match = pattern.exec(name)
    if (match && !allowed.includes(match[1])) return "not on the scale"
  }
  return banned.find(([pattern]) => pattern.test(name))?.[1]
}

/** Removes `hover:`, `sm:`, `data-[state=open]:` and the like. */
function withoutVariants(name) {
  let depth = 0
  let start = 0
  for (let at = 0; at < name.length; at += 1) {
    if (name[at] === "[") depth += 1
    if (name[at] === "]") depth -= 1
    if (name[at] === ":" && depth === 0) start = at + 1
  }
  return name.slice(start).replace(/^!|!$/g, "")
}

/** Class names live in strings; prose is in strings too, but never matches. */
function strings(source) {
  const code = source
    .replace(/\/\*[\s\S]*?\*\//g, (text) => text.replace(/[^\n]/g, " "))
    .replace(/(^|\s)\/\/.*$/gm, (text) => text.replace(/[^\n]/g, " "))
  return [...code.matchAll(/"([^"\n]*)"|`([^`]*)`/g)].map((match) => ({
    line: code.slice(0, match.index).split("\n").length,
    text: match[1] ?? match[2],
  }))
}

function files(folder) {
  let entries
  try {
    entries = readdirSync(folder, { withFileTypes: true })
  } catch {
    return []
  }
  return entries.flatMap((entry) => {
    const path = join(folder, entry.name)
    if (entry.isDirectory()) return files(path)
    return /\.tsx?$/.test(entry.name) ? [path] : []
  })
}

// Scanners need a QR code on true white, in dark mode too.
const exceptions = new Set(["apps/agent/components/store-link.tsx bg-white"])

const found = []
let checked = 0
for (const path of folders.flatMap((folder) => files(join(root, folder)))) {
  checked += 1
  const source = readFileSync(path, "utf8")
  for (const { line, text } of strings(source)) {
    for (const name of text.split(/\s+/)) {
      if (!/^[a-z!@*-][^"'(){}<>,;=]*$/.test(name.replace(/\[[^\]]*\]/g, ""))) {
        continue
      }
      const reason = problem(withoutVariants(name))
      if (reason && !exceptions.has(`${relative(root, path)} ${name}`)) {
        found.push(`${relative(root, path)}:${line}  ${name}  ${reason}`)
      }
    }
  }
  // Pictures drawn on the server cannot use classes.
  if (!path.endsWith("-image.tsx") && /\sstyle=\{\{(?!\s*"?--)/.test(source)) {
    found.push(
      `${relative(root, path)}  style={{…}}  use a class or a variable`
    )
  }
}

if (checked === 0) found.push("No files were found to check")
if (found.length) {
  console.error(found.join("\n"))
  console.error(`\n${found.length} places are off the design system.`)
  process.exit(1)
}
console.log(`${checked} files follow the design system.`)
