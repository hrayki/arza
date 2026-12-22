import {
  CalendarDays,
  CircleArrowUp,
  CircleCheck,
  Disc3,
  FileText,
  Folder,
  FolderOpen,
  Globe,
  ListMusic,
  ListVideo,
  Layers,
  type LucideIcon,
  MicVocal,
  Music,
  Settings,
} from "lucide-react"
import type { Subject } from "@/api/schema"
import { KINDS, type MediaKind } from "@/features/library/kinds"

const FILES = "var(--ochre)"
const MUSIC = "var(--verdigris)"
const WRITING = "var(--chart-3)"
const LIBRARY = "var(--indigo)"
const ARTICLES = "var(--slate)"
const CALENDAR = "var(--event)"
const PLAIN = "var(--muted-foreground)"

type Look = { name: string; icon: LucideIcon; color: string }

const title = (kind: MediaKind, color = LIBRARY): Look => ({ name: KINDS[kind].label, icon: KINDS[kind].icon, color })

const looks: Record<Subject, Look> = {
  note: { name: "Note", icon: FileText, color: WRITING },
  folder: { name: "Folder", icon: Folder, color: WRITING },
  event: { name: "Event", icon: CalendarDays, color: CALENDAR },
  task: { name: "Task", icon: CircleCheck, color: CALENDAR },
  file: { name: "File", icon: FileText, color: FILES },
  file_folder: { name: "Folder", icon: FolderOpen, color: FILES },
  movie: title("movie"),
  show: title("show"),
  episode: { name: "Episode", icon: ListVideo, color: LIBRARY },
  book: title("book"),
  game: title("game"),
  podcast: title("podcast"),
  article: title("article", ARTICLES),
  series: { name: "Series", icon: Layers, color: LIBRARY },
  album: { name: "Album", icon: Disc3, color: MUSIC },
  track: { name: "Song", icon: Music, color: MUSIC },
  artist: { name: "Artist", icon: MicVocal, color: MUSIC },
  playlist: { name: "Playlist", icon: ListMusic, color: MUSIC },
  settings: { name: "Setting", icon: Settings, color: PLAIN },
  address: { name: "Address", icon: Globe, color: PLAIN },
  update: { name: "Update", icon: CircleArrowUp, color: PLAIN },
}

const unknown: Look = { name: "Item", icon: FileText, color: PLAIN }

export const lookOf = (type?: Subject): Look => (type && looks[type]) ?? unknown
