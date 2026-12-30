import type { Metadata } from "next"

import "@workspace/ui/globals.css"
import { ThemeProvider } from "@workspace/ui/components/theme"
import { fontVariables } from "@workspace/ui/lib/fonts"
import { cn } from "@workspace/ui/lib/utils"

export const metadata: Metadata = {
  title: {
    default: "Dashchecker Administration",
    template: "%s · Dashchecker Administration",
  },
  description: "Orders, stock, agents and money for Dashchecker staff.",
  robots: { index: false, follow: false },
}

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode
}>) {
  return (
    <html
      data-scroll-behavior="smooth"
      className={cn("font-sans", fontVariables)}
      lang="en"
      suppressHydrationWarning
    >
      <body>
        <ThemeProvider>{children}</ThemeProvider>
      </body>
    </html>
  )
}
