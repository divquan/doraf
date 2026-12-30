import type { Metadata } from "next"

import "@workspace/ui/globals.css"
import { fontVariables } from "@workspace/ui/lib/fonts"
import { cn } from "@workspace/ui/lib/utils"

export const metadata: Metadata = {
  title: {
    default: "Dashchecker",
    template: "%s · Dashchecker",
  },
  description:
    "Buy WAEC result checkers with Mobile Money, or sell them from a store of your own.",
  icons: {
    icon: [
      { url: "/favicon.ico", sizes: "any" },
      { url: "/favicon.svg", type: "image/svg+xml" },
    ],
    apple: "/apple-touch-icon.png",
  },
}

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode
}>) {
  return (
    <html className={cn("light font-sans", fontVariables)} lang="en">
      <body>{children}</body>
    </html>
  )
}
