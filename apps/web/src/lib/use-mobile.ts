import { useSyncExternalStore } from "react"

const query = "(max-width: 767px)"

function subscribe(onChange: () => void) {
  const m = matchMedia(query)
  m.addEventListener("change", onChange)
  return () => m.removeEventListener("change", onChange)
}

export function useIsMobile() {
  return useSyncExternalStore(subscribe, () => matchMedia(query).matches)
}

export function useMedia(q: string) {
  return useSyncExternalStore(
    (onChange) => {
      const m = matchMedia(q)
      m.addEventListener("change", onChange)
      return () => m.removeEventListener("change", onChange)
    },
    () => matchMedia(q).matches,
  )
}

export function useTyping() {
  return useSyncExternalStore(subscribeFocus, typingNow)
}

function typingNow() {
  const el = document.activeElement as HTMLElement | null
  if (!el || !matchMedia("(pointer: coarse)").matches) return false
  if (el.isContentEditable) return true
  if (el instanceof HTMLTextAreaElement) return true
  return el instanceof HTMLInputElement && !["checkbox", "radio", "button", "submit", "range", "color", "file"].includes(el.type)
}

function subscribeFocus(onChange: () => void) {
  document.addEventListener("focusin", onChange)
  document.addEventListener("focusout", onChange)
  return () => {
    document.removeEventListener("focusin", onChange)
    document.removeEventListener("focusout", onChange)
  }
}
