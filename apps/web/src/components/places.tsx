import { useRouterState } from "@tanstack/react-router"
import {
  BookOpen,
  CalendarDays,
  Clapperboard,
  FolderOpen,
  Gamepad2,
  HeartPulse,
  Image,
  Library,
  Mic,
  Music,
  Newspaper,
  NotebookPen,
  Tv,
  Wallet,
  type LucideIcon,
} from "lucide-react"
import { useEffect, useSyncExternalStore } from "react"

export type PlaceId = "calendar" | "notes" | "articles" | "media" | "music" | "files" | "photos" | "money" | "health"

export type Door = { label: string; to: string; view?: string; exact?: boolean; icon: LucideIcon; color: string }

export type Place = { id: PlaceId; label: string; to: string; icon: LucideIcon; color: string; roots: string[]; doors: Door[] }

const TIME = "var(--event)"
const NOTES = "var(--chart-3)"
const ARTICLES = "var(--slate)"
const MEDIA = "var(--indigo)"
const MUSIC = "var(--verdigris)"
const FILES = "var(--ochre)"
const PHOTOS = "var(--sap)"
const MONEY = "var(--chart-2)"
const BODY = "var(--chart-5)"

const under = (path: string, root: string) => path === root || path.startsWith(root + "/")

export const mediaDoors: Door[] = [
  { label: "Movies", to: "/library/movies", icon: Clapperboard, color: MEDIA },
  { label: "Shows", to: "/library/shows", icon: Tv, color: MEDIA },
  { label: "Books", to: "/library/books", icon: BookOpen, color: MEDIA },
  { label: "Games", to: "/library/games", icon: Gamepad2, color: MEDIA },
  { label: "Podcasts", to: "/library/podcasts", icon: Mic, color: MEDIA },
]

const places: Place[] = [
  { id: "calendar", label: "Calendar", to: "/calendar", icon: CalendarDays, color: TIME, roots: ["/calendar"], doors: [] },
  { id: "notes", label: "Notes", to: "/notes", icon: NotebookPen, color: NOTES, roots: ["/notes"], doors: [] },
  { id: "articles", label: "Articles", to: "/library/articles", icon: Newspaper, color: ARTICLES, roots: ["/library/articles"], doors: [] },
  {
    id: "media",
    label: "Media",
    to: "/library",
    icon: Library,
    color: MEDIA,
    roots: ["/library"],
    doors: [{ label: "Media", to: "/library", exact: true, icon: Library, color: MEDIA }, ...mediaDoors],
  },
  { id: "music", label: "Music", to: "/music", icon: Music, color: MUSIC, roots: ["/music"], doors: [] },
  { id: "files", label: "Files", to: "/files", icon: FolderOpen, color: FILES, roots: ["/files"], doors: [] },
  { id: "photos", label: "Photos", to: "/photos", icon: Image, color: PHOTOS, roots: ["/photos"], doors: [] },
  {
    id: "money",
    label: "Money",
    to: "/money",
    icon: Wallet,
    color: MONEY,
    roots: ["/money"],
    doors: [
      { label: "Overview", to: "/money", icon: Wallet, color: MONEY },
      { label: "Transactions", to: "/money", view: "transactions", icon: Wallet, color: MONEY },
    ],
  },
  {
    id: "health",
    label: "Health",
    to: "/health",
    icon: HeartPulse,
    color: BODY,
    roots: ["/health"],
    doors: [
      { label: "Today", to: "/health", icon: HeartPulse, color: BODY },
      { label: "Workouts", to: "/health", view: "workouts", icon: HeartPulse, color: BODY },
    ],
  },
]

/** Arza's pages, in the order every list of them is drawn. */
export function usePlaces(): Place[] {
  return places
}

let belongs: string | null = null
const listeners = new Set<() => void>()
const subscribe = (l: () => void) => (listeners.add(l), () => void listeners.delete(l))

/** A thing's page whose address is shared with other kinds (a book's and an article's are both under /library) says
 * which page it belongs to, so the list and the phone's top bar point there. */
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

/** Where the person is: the page, its tabs, and the one that's open. */
export function usePlace(): { place: PlaceId | null; doors: Door[]; active?: Door } {
  const path = useHerePath()
  const view = useRouterState({ select: (s) => (s.location.search as { view?: string }).view })
  const here = places.find((p) => p.roots.some((r) => under(path, r)))
  const doors = here?.doors ?? []
  const active = doors.find(
    (d) => (d.exact ? path === d.to : under(path, d.to)) && d.view === (doors.some((x) => x.view === view) ? view : undefined),
  )
  return { place: here?.id ?? null, doors, active }
}

const sections: [string, string][] = [
  ["/settings", "Settings"],
  ["/activity", "Recent activity"],
]

/** The name a phone's top bar gives the page, which a page's own heading then doesn't repeat. */
export function usePageName(): string {
  const path = useHerePath()
  const { place } = usePlace()
  return places.find((p) => p.id === place)?.label ?? sections.find(([root]) => under(path, root))?.[1] ?? "Arza"
}

/** A page's name by its address, as the list beside the page names it, for links back to it. */
export function usePageNames(): (path: string) => string | undefined {
  return (path) => {
    const door = mediaDoors.find((d) => d.to === path)
    if (door) return door.label
    return places.find((p) => p.to === path)?.label
  }
}
