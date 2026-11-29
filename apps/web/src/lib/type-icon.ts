import {
  CalendarDays,
  CircleCheck,
  ClipboardList,
  Disc3,
  Dumbbell,
  FileText,
  Folder,
  FolderOpen,
  ListMusic,
  ListVideo,
  MicVocal,
  Music,
  PiggyBank,
  Receipt,
  Scale,
  Wallet,
  type LucideIcon,
} from "lucide-react"
import { KINDS, type MediaKind } from "@/features/library/kinds"

const TRAINING = "var(--chart-5)"
const FILES = "var(--ochre)"
const MUSIC = "var(--verdigris)"
const MONEY = "var(--chart-2)"
const WRITING = "var(--chart-3)"
const LIBRARY = "var(--indigo)"
const ARTICLES = "var(--slate)"
const CALENDAR = "var(--event)"
const PLAIN = "var(--muted-foreground)"

// Each kind of thing in the colour its part of Arza already wears (training blue, food orange, money green…).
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
  workout: { name: "Workout", icon: Dumbbell, color: TRAINING },
  routine: { name: "Routine", icon: ClipboardList, color: TRAINING },
  measurement: { name: "Measurement", icon: Scale, color: TRAINING },
  transaction: { name: "Transaction", icon: Receipt, color: MONEY },
  budget: { name: "Budget", icon: PiggyBank, color: MONEY },
  money_account: { name: "Account", icon: Wallet, color: MONEY },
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
