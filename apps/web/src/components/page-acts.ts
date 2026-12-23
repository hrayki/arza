import type { LucideIcon } from "lucide-react"
import { useEffect, useLayoutEffect, useSyncExternalStore } from "react"

export type PageAct = { key: string; label: string; icon: LucideIcon; color?: string; run: () => void; title?: string; placed?: boolean }

const none: PageAct[] = []
let offered = none
let invited: string | undefined
const listeners = new Set<() => void>()
const subscribe = (l: () => void) => (listeners.add(l), () => void listeners.delete(l))
const tell = () => listeners.forEach((l) => l())

function offer(acts: PageAct[]) {
  offered = acts
  tell()
}

function invite(key: string | undefined) {
  invited = key
  tell()
}

export function useOffered(acts: PageAct[] = none) {
  useEffect(() => offer(acts))
  useEffect(() => () => offer(none), [])
}

export const usePageActs = () => useSyncExternalStore(subscribe, () => offered)

export function useInvites(key: string | undefined) {
  useLayoutEffect(() => {
    if (!key) return
    invite(key)
    return () => invite(undefined)
  }, [key])
}

export const useInvited = () => useSyncExternalStore(subscribe, () => invited)
