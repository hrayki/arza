import { useSyncExternalStore } from "react"

type Finding = { words: string; task?: boolean }

let finding: Finding | null = null
const listeners = new Set<() => void>()
const subscribe = (l: () => void) => (listeners.add(l), () => void listeners.delete(l))

export function find(next: Finding | null) {
  finding = next
  for (const tell of listeners) tell()
}

export const isFinding = () => finding !== null

export const useFinding = () => useSyncExternalStore(subscribe, () => finding)
