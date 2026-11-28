import { ApiError } from "@/api/client"
import { isStaleBuild } from "@/lib/new-version"

const sent = new Set<string>()
let count = 0

export function reportError(err: unknown) {
  if (err instanceof ApiError || (err instanceof DOMException && err.name === "AbortError") || isStaleBuild(err)) return
  const e = err instanceof Error ? err : new Error(typeof err === "string" ? err : "Unknown error")
  const message = `${e.name && e.name !== "Error" ? e.name + ": " : ""}${e.message || "Unknown error"}`.slice(0, 2000)
  if (sent.has(message) || count >= 10) return
  sent.add(message)
  count++
  console.error(message, e.stack ?? "")
}

export function reportUncaught() {
  window.addEventListener("error", (e) => {
    if (e.error) reportError(e.error)
  })
  window.addEventListener("unhandledrejection", (e) => reportError(e.reason))
}
