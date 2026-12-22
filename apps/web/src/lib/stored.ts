import { useSyncExternalStore } from "react"

const prefix = "arza."
const theme = "arza.theme"

type Where = "local" | "session"

const forgetting = new Set<() => void>()

function area(where: Where): Storage | null {
  try {
    return where === "local" ? localStorage : sessionStorage
  } catch {
    return null
  }
}

function read(where: Where, name: string): string | null {
  try {
    return area(where)?.getItem(name) ?? null
  } catch {
    return null
  }
}

function write(where: Where, name: string, value: unknown): boolean {
  try {
    const kept = area(where)
    if (!kept) return false
    if (value === undefined) kept.removeItem(name)
    else kept.setItem(name, typeof value === "string" ? value : JSON.stringify(value))
    return true
  } catch {
    return false
  }
}

function parsed(raw: string | null): unknown {
  if (raw === null) return undefined
  try {
    return JSON.parse(raw)
  } catch {
    return raw
  }
}

export type Stored<T> = {
  get: () => T
  set: (value: T | undefined) => boolean
  use: () => T
  watch: (changed: () => void) => () => void
}

export function stored<T>(name: `arza.${string}`, accept: (kept: unknown) => T, where: Where = "local"): Stored<T> {
  const listeners = new Set<() => void>()
  let raw = read(where, name)
  let value = accept(parsed(raw))
  const tell = () => listeners.forEach((l) => l())
  const look = () => {
    const now = read(where, name)
    if (now === raw) return
    raw = now
    value = accept(parsed(now))
    tell()
  }
  const subscribe = (l: () => void) => {
    if (listeners.size === 0) window.addEventListener("storage", look)
    listeners.add(l)
    return () => {
      listeners.delete(l)
      if (listeners.size === 0) window.removeEventListener("storage", look)
    }
  }
  if (name !== theme)
    forgetting.add(() => {
      raw = null
      value = accept(undefined)
      tell()
    })
  const get = () => {
    if (listeners.size === 0) look()
    return value
  }
  return {
    get,
    set: (next) => {
      const kept = write(where, name, next)
      raw = read(where, name)
      value = accept(next)
      tell()
      return kept
    },
    use: () => useSyncExternalStore(subscribe, get),
    watch: subscribe,
  }
}

export const oneOf =
  <T extends string>(allowed: readonly T[], otherwise: T) =>
  (kept: unknown): T =>
    allowed.find((a) => a === kept) ?? otherwise

export const strings = (kept: unknown): string[] => (Array.isArray(kept) ? kept.filter((k) => typeof k === "string") : [])

export function shelf<T>(name: `arza.${string}.`, accept: (kept: unknown) => T | undefined) {
  const names = () => {
    const kept = area("local")
    return kept ? Array.from({ length: kept.length }, (_, i) => kept.key(i) ?? "").filter((k) => k.startsWith(name)) : []
  }
  return {
    all: () =>
      names().flatMap((key) => {
        const value = accept(parsed(read("local", key)))
        return value === undefined ? [] : [{ key: key.slice(name.length), value }]
      }),
    put: (key: string, value: T) => write("local", name + key, value),
    remove: (key: string) => void write("local", name + key, undefined),
  }
}

export function forgetStored() {
  for (const where of ["local", "session"] as const) {
    const kept = area(where)
    if (!kept) continue
    for (const name of Object.keys(kept)) if (name.startsWith(prefix) && name !== theme) write(where, name, undefined)
  }
  for (const forget of forgetting) forget()
}
