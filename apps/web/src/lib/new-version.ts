import { apiUrl } from "@/api/client"

const stale = /dynamically imported module|Importing a module script failed|error loading dynamically imported|Unable to preload CSS/i

export const isStaleBuild = (err: unknown) => stale.test(err instanceof Error ? err.message : String(err ?? ""))

export async function reloadForNewVersion() {
  const answers = await fetch(apiUrl("/healthz", {}), { cache: "no-store" }).then(
    (res) => res.ok,
    () => false,
  )
  if (!answers) return
  const key = "arza:reloaded-for-version"
  try {
    const last = Number(sessionStorage.getItem(key) ?? 0)
    if (Date.now() - last < 30_000) return
    sessionStorage.setItem(key, String(Date.now()))
  } catch {
    return
  }
  location.reload()
}

export function reloadOnNewVersion() {
  window.addEventListener("vite:preloadError", () => void reloadForNewVersion())
}
