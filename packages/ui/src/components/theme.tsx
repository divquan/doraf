"use client"

import * as React from "react"
import { ThemeProvider as NextThemesProvider, useTheme } from "next-themes"

import { Segmented } from "@workspace/ui/components/toggle-group"

function ThemeProvider({ children }: { children: React.ReactNode }) {
  return (
    <NextThemesProvider
      attribute="class"
      defaultTheme="system"
      disableTransitionOnChange
      enableSystem
      scriptProps={{ suppressHydrationWarning: true }}
    >
      {children}
    </NextThemesProvider>
  )
}

const choices = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
] as const

type Choice = (typeof choices)[number]["value"]

const subscribe = () => () => {}

function ThemeSelector({ className }: { className?: string }) {
  const { theme, setTheme } = useTheme()
  // The stored choice is only known in the browser.
  const mounted = React.useSyncExternalStore(
    subscribe,
    () => true,
    () => false
  )
  return (
    <Segmented<Choice>
      className={className}
      label="Appearance"
      onChange={setTheme}
      options={choices}
      value={mounted ? ((theme as Choice | undefined) ?? "system") : "system"}
    />
  )
}

export { ThemeProvider, ThemeSelector }
