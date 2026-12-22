import { useMedia } from "@/lib/use-mobile"
import { oneOf, stored } from "@/lib/stored"

export const themeChoices = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "Automatic" },
] as const

export type ThemePreference = (typeof themeChoices)[number]["value"]

const preference = stored(
  "arza.theme",
  oneOf<ThemePreference>(
    themeChoices.map((c) => c.value),
    "system",
  ),
)
const darkDevice = "(prefers-color-scheme: dark)"

const resolve = (chosen: ThemePreference, deviceIsDark: boolean) => (chosen === "system" ? (deviceIsDark ? "dark" : "light") : chosen)

const now = () => resolve(preference.get(), matchMedia(darkDevice).matches)

function apply() {
  const dark = now() === "dark"
  document.documentElement.classList.toggle("dark", dark)
  document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')?.setAttribute("content", dark ? "#15120f" : "#faf6ee")
}

matchMedia(darkDevice).addEventListener("change", apply)
preference.watch(apply)

export function setTheme(chosen: ThemePreference) {
  preference.set(chosen === "system" ? undefined : chosen)
}

export function toggleTheme() {
  setTheme(now() === "dark" ? "light" : "dark")
}

export function useTheme() {
  const chosen = preference.use()
  return { preference: chosen, resolved: resolve(chosen, useMedia(darkDevice)) }
}
