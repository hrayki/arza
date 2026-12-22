import { format } from "date-fns"
import { useSyncExternalStore } from "react"

function everyMinute(changed: () => void) {
  let timer: number
  const next = () => {
    timer = window.setTimeout(
      () => {
        changed()
        next()
      },
      60_000 - (Date.now() % 60_000),
    )
  }
  next()
  document.addEventListener("visibilitychange", changed)
  window.addEventListener("focus", changed)
  return () => {
    window.clearTimeout(timer)
    document.removeEventListener("visibilitychange", changed)
    window.removeEventListener("focus", changed)
  }
}

const today = () => format(new Date(), "yyyy-MM-dd")
const minute = () => Math.floor(Date.now() / 60_000) * 60_000

export const useToday = () => useSyncExternalStore(everyMinute, today)

export const useMinute = () => useSyncExternalStore(everyMinute, minute)
