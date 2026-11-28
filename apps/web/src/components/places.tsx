import { useRouterState } from "@tanstack/react-router"
import {
  CalendarDays,
  Feather,
  FolderOpen,
  HeartPulse,
  Image,
  Library,
  Music,
  NotebookPen,
  ScrollText,
  Sun,
  Utensils,
  Wallet,
  type LucideIcon,
} from "lucide-react"
import { useEffect, useSyncExternalStore } from "react"
import { useShownTypes, type LibraryEntry } from "@/features/library/library-types"

export type PlaceId = "today" | "library" | "ledgers"

export type Door = { label: string; to: string; icon: LucideIcon; color: string; front?: boolean; also?: string[] }

export type Place = { id: PlaceId; label: string; to: string; icon: LucideIcon; color: string; doors: Door[] }

const TODAY = "var(--rubric)"
const TIME = "var(--event)"
const LIBRARY = "var(--chart-3)"
const FILES = "var(--chart-1)"
const MONEY = "var(--chart-2)"
const FOOD = "var(--chart-4)"
const BODY = "var(--chart-5)"

const roots: Record<PlaceId, string[]> = {
  today: ["/today", "/calendar", "/week"],
  library: ["/library", "/notes", "/files", "/photos", "/music"],
  ledgers: ["/money", "/food", "/health"],
}

const under = (path: string, root: string) => path === root || path.startsWith(root + "/")

/** The library's kinds as pages. What's browsed with the same question is one page: movies with shows, and
 * organisations as a tab of people. */
function kindDoors(shown: LibraryEntry[]): Door[] {
  const has = (kind: string) => shown.some((e) => e.kind === kind)
  return shown.flatMap((e): Door[] => {
    const door = { label: e.label, to: e.path, icon: e.icon as LucideIcon, color: LIBRARY }
    if (e.kind === "show" && has("movie")) return []
    if (e.kind === "movie" && has("show")) return [{ ...door, label: "Movies & shows" }]
    return [door]
  })
}

/** Arza's places and the pages each holds, in the order every list of them is drawn. */
export function usePlaces(): Place[] {
  const shown = useShownTypes()
  return [
    {
      id: "today",
      label: "Today",
      to: "/today",
      icon: Sun,
      color: TODAY,
      doors: [
        { label: "Today", to: "/today", icon: Sun, color: TODAY, front: true },
        { label: "Calendar", to: "/calendar", icon: CalendarDays, color: TIME },
        { label: "The week", to: "/week", icon: Feather, color: TIME },
      ],
    },
    {
      id: "library",
      label: "Library",
      to: "/library",
      icon: Library,
      color: LIBRARY,
      doors: [
        { label: "Everything", to: "/library", icon: Library, color: LIBRARY, front: true },
        ...kindDoors(shown),
        { label: "Notes", to: "/notes", icon: NotebookPen, color: LIBRARY },
        { label: "Files", to: "/files", icon: FolderOpen, color: FILES },
        { label: "Photos", to: "/photos", icon: Image, color: FILES },
        { label: "Music", to: "/music", icon: Music, color: LIBRARY },
      ],
    },
    {
      id: "ledgers",
      label: "Ledgers",
      to: "/money",
      icon: ScrollText,
      color: MONEY,
      doors: [
        { label: "Money", to: "/money", icon: Wallet, color: MONEY },
        { label: "Food", to: "/food", icon: Utensils, color: FOOD },
        { label: "Health", to: "/health", icon: HeartPulse, color: BODY },
      ],
    },
  ]
}

const ledgerKey = "arza.ledger"

/** Where a place's own button leads: Ledgers opens on the ledger last looked at. */
export function placeTo(p: Place) {
  return p.id === "ledgers" ? (sessionStorage.getItem(ledgerKey) ?? p.to) : p.to
}

export function useRememberLedger() {
  const { place, active } = usePlace()
  useEffect(() => {
    if (place === "ledgers" && active) sessionStorage.setItem(ledgerKey, active.to)
  }, [place, active])
}

let belongs: string | null = null
const listeners = new Set<() => void>()
const subscribe = (l: () => void) => (listeners.add(l), () => void listeners.delete(l))

/** A thing's page whose address is shared with other kinds (a recipe's and a place's are under /people) says which
 * page it belongs to, so the list and the phone's top bar point there. */
export function useBelongsTo(path: string) {
  useEffect(() => {
    belongs = path
    listeners.forEach((l) => l())
    return () => {
      belongs = null
      listeners.forEach((l) => l())
    }
  }, [path])
}

function useHerePath() {
  const path = useRouterState({ select: (s) => s.location.pathname })
  return useSyncExternalStore(subscribe, () => belongs) ?? path
}

/** Where the person is: the place, its pages, and the one that's open. */
export function usePlace(): { place: PlaceId | null; doors: Door[]; active?: Door } {
  const path = useHerePath()
  const places = usePlaces()
  const here = places.find((p) => roots[p.id].some((r) => under(path, r)))
  const doors = here?.doors ?? []
  const active = doors.find((d) => (d.front ? path === d.to : under(path, d.to) || d.also?.some((r) => under(path, r))))
  return { place: here?.id ?? null, doors, active }
}

const sections: [string, string][] = [
  ["/settings", "Settings"],
  ["/trash", "Trash"],
  ["/household", "Household"],
  ["/shared", "Shared with me"],
]

/** The name a phone's top bar gives the page, which a page's own heading then doesn't repeat. */
export function usePageName(): string {
  const path = useHerePath()
  const places = usePlaces()
  const { place, active } = usePlace()
  const here = places.find((p) => p.id === place)?.label
  return (active?.front ? here : active?.label) ?? here ?? sections.find(([root]) => under(path, root))?.[1] ?? "Arza"
}

/** A page's name by its address, as the list beside the page names it, for links back to it. */
export function usePageNames(): (path: string) => string | undefined {
  const places = usePlaces()
  return (path) => {
    for (const p of places) {
      const door = p.doors.find((d) => d.to === path)
      if (door) return door.front ? p.label : door.label
      if (p.to === path) return p.label
    }
    return undefined
  }
}
