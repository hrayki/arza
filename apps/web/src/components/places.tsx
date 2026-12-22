import { useRouterState } from "@tanstack/react-router"
import {
  BookOpen,
  CalendarDays,
  Clapperboard,
  FolderOpen,
  Gamepad2,
  History,
  House,
  Image,
  Library,
  Mic,
  Music,
  Newspaper,
  NotebookPen,
  Settings,
  Tv,
  type LucideIcon,
} from "lucide-react"
import { useEffect, useSyncExternalStore } from "react"

export type PlaceId = "home" | "calendar" | "notes" | "articles" | "media" | "music" | "files" | "photos"

export type PagePath =
  | "/"
  | "/calendar"
  | "/notes"
  | "/library"
  | "/library/movies"
  | "/library/shows"
  | "/library/books"
  | "/library/games"
  | "/library/podcasts"
  | "/library/articles"
  | "/music"
  | "/files"
  | "/photos"
  | "/settings"
  | "/activity"

export type Door = { label: string; to: PagePath; exact?: boolean; icon: LucideIcon; color: string }

export type Place = {
  id: PlaceId
  label: string
  letter: string
  to: PagePath
  icon: LucideIcon
  color: string
  roots: string[]
  doors: Door[]
}

const HOME = "var(--rubric)"
const TIME = "var(--event)"
const NOTES = "var(--chart-3)"
const ARTICLES = "var(--slate)"
const MEDIA = "var(--indigo)"
const MUSIC = "var(--verdigris)"
const FILES = "var(--ochre)"
const PHOTOS = "var(--sap)"

const under = (path: string, root: string) => path === root || path.startsWith(root + "/")

export const mediaDoors: Door[] = [
  { label: "Movies", to: "/library/movies", icon: Clapperboard, color: MEDIA },
  { label: "Shows", to: "/library/shows", icon: Tv, color: MEDIA },
  { label: "Books", to: "/library/books", icon: BookOpen, color: MEDIA },
  { label: "Games", to: "/library/games", icon: Gamepad2, color: MEDIA },
  { label: "Podcasts", to: "/library/podcasts", icon: Mic, color: MEDIA },
]

export const places: Place[] = [
  { id: "home", label: "Home", letter: "H", to: "/", icon: House, color: HOME, roots: ["/"], doors: [] },
  { id: "calendar", label: "Calendar", letter: "C", to: "/calendar", icon: CalendarDays, color: TIME, roots: ["/calendar"], doors: [] },
  { id: "notes", label: "Notes", letter: "N", to: "/notes", icon: NotebookPen, color: NOTES, roots: ["/notes"], doors: [] },
  {
    id: "articles",
    label: "Articles",
    letter: "A",
    to: "/library/articles",
    icon: Newspaper,
    color: ARTICLES,
    roots: ["/library/articles"],
    doors: [],
  },
  {
    id: "media",
    label: "Media",
    letter: "M",
    to: "/library",
    icon: Library,
    color: MEDIA,
    roots: ["/library"],
    doors: [{ label: "All", to: "/library", exact: true, icon: Library, color: MEDIA }, ...mediaDoors],
  },
  { id: "music", label: "Music", letter: "U", to: "/music", icon: Music, color: MUSIC, roots: ["/music"], doors: [] },
  { id: "files", label: "Files", letter: "F", to: "/files", icon: FolderOpen, color: FILES, roots: ["/files"], doors: [] },
  { id: "photos", label: "Photos", letter: "P", to: "/photos", icon: Image, color: PHOTOS, roots: ["/photos"], doors: [] },
]

export const usePlaces = (): Place[] => places

let belongs: string | null = null
const listeners = new Set<() => void>()
const subscribe = (l: () => void) => (listeners.add(l), () => void listeners.delete(l))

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

export function usePlace(): { place: PlaceId | null; doors: Door[]; active?: Door } {
  const path = useHerePath()
  const here = places.find((p) => p.roots.some((r) => under(path, r)))
  const doors = here?.doors ?? []
  const active = doors.find((d) => (d.exact ? path === d.to : under(path, d.to)))
  return { place: here?.id ?? null, doors, active }
}

export const sections: Pick<Door, "label" | "to" | "icon">[] = [
  { label: "Recent activity", to: "/activity", icon: History },
  { label: "Settings", to: "/settings", icon: Settings },
]

export function usePageName(): string {
  const path = useHerePath()
  const { place } = usePlace()
  return places.find((p) => p.id === place)?.label ?? sections.find((s) => under(path, s.to))?.label ?? "Arza"
}

export function usePageNames(): (path: string) => string | undefined {
  return (path) => {
    return [...mediaDoors, ...places, ...sections].find((p) => p.to === path)?.label
  }
}
