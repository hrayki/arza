import {
  CalendarDays,
  CircleCheck,
  Disc3,
  FileText,
  Folder,
  FolderOpen,
  Globe,
  ListMusic,
  ListVideo,
  type LucideIcon,
  MicVocal,
  Music,
} from "lucide-react"
import { KINDS, type MediaKind } from "@/features/library/kinds"

const FILES = "var(--ochre)"
const MUSIC = "var(--verdigris)"
const WRITING = "var(--chart-3)"
const LIBRARY = "var(--indigo)"
const ARTICLES = "var(--slate)"
const CALENDAR = "var(--event)"
const PLAIN = "var(--muted-foreground)"

const others: Record<string, { name: string; icon: LucideIcon; color: string }> = {
  note: { name: "Note", icon: FileText, color: WRITING },
  folder: { name: "Folder", icon: Folder, color: WRITING },
  event: { name: "Event", icon: CalendarDays, color: CALENDAR },
  task: { name: "Task", icon: CircleCheck, color: CALENDAR },
  file: { name: "File", icon: FileText, color: FILES },
  file_folder: { name: "Folder", icon: FolderOpen, color: FILES },
  episode: { name: "Episode", icon: ListVideo, color: LIBRARY },
  album: { name: "Album", icon: Disc3, color: MUSIC },
  track: { name: "Song", icon: Music, color: MUSIC },
  artist: { name: "Artist", icon: MicVocal, color: MUSIC },
  playlist: { name: "Playlist", icon: ListMusic, color: MUSIC },
  address: { name: "Address", icon: Globe, color: PLAIN },
}

export function typeName(type: string): string {
  return KINDS[type as MediaKind]?.label ?? others[type]?.name ?? type
}

export function typeIcon(type: string): LucideIcon {
  return KINDS[type as MediaKind]?.icon ?? others[type]?.icon ?? FileText
}

export function typeColor(type: string): string {
  if (type === "article") return ARTICLES
  if (type in KINDS) return LIBRARY
  return others[type]?.color ?? PLAIN
}
