const stale = /dynamically imported module|Importing a module script failed|error loading dynamically imported|Unable to preload CSS/i

export const isStaleBuild = (err: unknown) => stale.test(err instanceof Error ? err.message : String(err ?? ""))

export function reloadForNewVersion(): boolean {
  const key = "arza:reloaded-for-version"
  try {
    const last = Number(sessionStorage.getItem(key) ?? 0)
    if (Date.now() - last < 30_000) return false
    sessionStorage.setItem(key, String(Date.now()))
  } catch {
    return false
  }
  location.reload()
  return true
}

export function reloadOnNewVersion() {
  window.addEventListener("vite:preloadError", () => reloadForNewVersion())
}
