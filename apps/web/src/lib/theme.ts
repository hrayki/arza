import { useSyncExternalStore } from "react"

export type ThemePreference = "light" | "dark" | "system"

const KEY = "arza.theme"
const listeners = new Set<() => void>()
const media = window.matchMedia("(prefers-color-scheme: dark)")

function readPreference(): ThemePreference {
  try {
    const v = localStorage.getItem(KEY)
    if (v === "light" || v === "dark") return v
  } catch {
    /* storage unavailable */
  }
  return "system"
}

function resolved(pref: ThemePreference): "light" | "dark" {
  if (pref === "system") return media.matches ? "dark" : "light"
  return pref
}

function apply() {
  const dark = resolved(readPreference()) === "dark"
  document.documentElement.classList.toggle("dark", dark)
  document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')?.setAttribute("content", dark ? "#15120f" : "#faf6ee")
  listeners.forEach((l) => l())
}

media.addEventListener("change", apply)

export function setTheme(pref: ThemePreference) {
  try {
    if (pref === "system") localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, pref)
  } catch {
    /* storage unavailable */
  }
  apply()
}

export const themeChoices: { value: ThemePreference; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "Automatic" },
]

export function toggleTheme() {
  setTheme(resolved(readPreference()) === "dark" ? "light" : "dark")
}

function subscribe(l: () => void) {
  listeners.add(l)
  return () => listeners.delete(l)
}

export function useTheme() {
  const preference = useSyncExternalStore(subscribe, readPreference)
  return { preference, resolved: resolved(preference) }
}
