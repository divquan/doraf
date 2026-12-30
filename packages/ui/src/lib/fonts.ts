import { Reddit_Mono, Reddit_Sans } from "next/font/google"

// Reddit Sans is the one voice of the product. Few text faces contain the cedi
// sign (₵, U+20B5) and tabular figures; this one has both, so an amount never
// borrows a glyph from another font.
const sans = Reddit_Sans({
  subsets: ["latin", "latin-ext"],
  variable: "--font-reddit-sans",
})

// Its mono is for things a person copies character by character: serial
// numbers, PINs and references. Never for money.
const mono = Reddit_Mono({
  subsets: ["latin"],
  variable: "--font-reddit-mono",
  preload: false,
})

export const fontVariables = `${sans.variable} ${mono.variable}`
