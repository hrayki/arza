import { apiUrl } from "@/api/client"
import { stored } from "@/lib/stored"

const reloaded = stored("arza.reloaded-for-version", (at) => (typeof at === "number" ? at : 0), "session")

const stale = /dynamically imported module|Importing a module script failed|error loading dynamically imported|Unable to preload CSS/i

export const isStaleBuild = (err: unknown) => stale.test(err instanceof Error ? err.message : String(err ?? ""))

export async function reloadForNewVersion() {
  const answers = await fetch(apiUrl("/healthz", {}), { cache: "no-store" }).then(
    (res) => res.ok,
    () => false,
  )
  if (!answers) return
  if (Date.now() - reloaded.get() < 30_000) return
  if (reloaded.set(Date.now())) location.reload()
}

export function reloadOnNewVersion() {
  window.addEventListener("vite:preloadError", () => void reloadForNewVersion())
}
