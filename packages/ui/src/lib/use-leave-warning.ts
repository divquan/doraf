import { useEffect } from "react"

const question = "You have changes that are not saved. Leave without saving?"

/** Asks before a person leaves a page with unsaved work, by link or by tab. */
export function useLeaveWarning(unsaved: boolean) {
  useEffect(() => {
    if (!unsaved) return

    function onUnload(event: BeforeUnloadEvent) {
      event.preventDefault()
    }
    function onClick(event: MouseEvent) {
      const link = (event.target as Element | null)?.closest?.("a[href]")
      if (!(link instanceof HTMLAnchorElement)) return
      if (link.target === "_blank" || link.hasAttribute("download")) return
      if (link.origin !== window.location.origin) return
      if (link.pathname === window.location.pathname && link.hash) return
      if (window.confirm(question)) return
      event.preventDefault()
      event.stopPropagation()
    }

    window.addEventListener("beforeunload", onUnload)
    document.addEventListener("click", onClick, true)
    return () => {
      window.removeEventListener("beforeunload", onUnload)
      document.removeEventListener("click", onClick, true)
    }
  }, [unsaved])
}
