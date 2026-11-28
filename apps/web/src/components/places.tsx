import {
  Activity,
  BookOpen,
  CalendarDays,
  Dumbbell,
  FileText,
  Film,
  FolderOpen,
  Gamepad2,
  Headphones,
  Music,
  Newspaper,
  Plug,
  Settings,
  Utensils,
  Wallet,
  type LucideIcon,
} from "lucide-react"

export type PlaceGroup = "top" | "workshop" | "library" | "ledgers" | "bottom"

export type Place = {
  id: string
  to: string
  label: string
  group: PlaceGroup
  icon: LucideIcon
  tone: string
  ledgerKey?: string
}

export const PLACES: Place[] = [
  { id: "activity", to: "/", label: "Recent activity", group: "top", icon: Activity, tone: "text-vermilion" },
  { id: "schedule", to: "/schedule", label: "Schedule", group: "workshop", icon: CalendarDays, tone: "text-azurite" },
  { id: "notes", to: "/notes", label: "Notes", group: "workshop", icon: FileText, tone: "text-foreground" },
  { id: "files", to: "/files", label: "Files & photos", group: "workshop", icon: FolderOpen, tone: "text-azurite" },
  { id: "books", to: "/books", label: "Books", group: "library", icon: BookOpen, tone: "text-ochre" },
  { id: "movies", to: "/movies", label: "Movies & shows", group: "library", icon: Film, tone: "text-madder" },
  { id: "games", to: "/games", label: "Games", group: "library", icon: Gamepad2, tone: "text-earth" },
  { id: "podcasts", to: "/podcasts", label: "Podcasts", group: "library", icon: Headphones, tone: "text-azurite" },
  { id: "articles", to: "/articles", label: "Articles", group: "library", icon: Newspaper, tone: "text-foreground" },
  { id: "music", to: "/music", label: "Music", group: "library", icon: Music, tone: "text-madder" },
  { id: "money", to: "/money", label: "Money", group: "ledgers", icon: Wallet, tone: "text-earth", ledgerKey: "money" },
  { id: "food", to: "/food", label: "Food", group: "ledgers", icon: Utensils, tone: "text-ochre", ledgerKey: "food" },
  {
    id: "training",
    to: "/training",
    label: "Training & body",
    group: "ledgers",
    icon: Dumbbell,
    tone: "text-madder",
    ledgerKey: "training",
  },
  { id: "connect", to: "/connect", label: "Connect your AI", group: "bottom", icon: Plug, tone: "text-muted-foreground" },
  { id: "settings", to: "/settings", label: "Settings", group: "bottom", icon: Settings, tone: "text-muted-foreground" },
]

export function placeNameForPath(pathname: string): string {
  const exact = PLACES.find((p) => p.to === pathname)
  if (exact) return exact.label
  const prefix = PLACES.find((p) => p.to !== "/" && pathname.startsWith(p.to))
  return prefix?.label ?? "Arza"
}
