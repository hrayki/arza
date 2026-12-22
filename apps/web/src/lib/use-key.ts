import { useEffect, useEffectEvent } from "react"

export const writesHere = (at: EventTarget | null) =>
  at instanceof HTMLElement && (at.isContentEditable || at.matches("input, textarea, select"))

export function useKey(onKey: (e: KeyboardEvent) => void) {
  const press = useEffectEvent((e: KeyboardEvent) => {
    if (e.ctrlKey || e.metaKey || e.altKey || writesHere(e.target) || document.querySelector("[role=dialog], [role=menu], [role=listbox]"))
      return
    onKey(e)
  })
  useEffect(() => {
    const listen = (e: KeyboardEvent) => press(e)
    window.addEventListener("keydown", listen)
    return () => window.removeEventListener("keydown", listen)
  }, [])
}
