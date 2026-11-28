import {
  Apple,
  CalendarDays,
  CircleCheck,
  ClipboardList,
  Dumbbell,
  FileText,
  Folder,
  FolderOpen,
  Library,
  ListMusic,
  ListVideo,
  MicVocal,
  Music,
  PiggyBank,
  Receipt,
  Scale,
  Terminal,
  Timer,
  Utensils,
  Wallet,
  type LucideIcon,
} from "lucide-react"
import { KINDS, type MediaKind } from "@/features/library/kinds"
import { COLLECTIONS, type CollectionKind } from "@/features/people/kinds"

const TRAINING = "var(--chart-5)"
const FILES = "var(--chart-1)"
const FOOD = "var(--chart-4)"
const MUSIC = "var(--chart-3)"
const MONEY = "var(--chart-2)"
const WRITING = "var(--chart-3)"
const LIBRARY = "var(--chart-3)"
const CALENDAR = "var(--event)"
const PLAIN = "var(--muted-foreground)"

// Each kind of thing in the colour its part of Arza already wears (training blue, food orange, money green…).
const others: Record<string, { name: string; icon: LucideIcon; color: string }> = {
  note: { name: "Note", icon: FileText, color: WRITING },
  folder: { name: "Folder", icon: Folder, color: WRITING },
  command: { name: "Command", icon: Terminal, color: WRITING },
  event: { name: "Event", icon: CalendarDays, color: CALENDAR },
  task: { name: "Task", icon: CircleCheck, color: CALENDAR },
  file: { name: "File", icon: FileText, color: FILES },
  file_folder: { name: "Folder", icon: FolderOpen, color: FILES },
  episode: { name: "Episode", icon: ListVideo, color: LIBRARY },
  series: { name: "Series", icon: Library, color: LIBRARY },
  track: { name: "Song", icon: Music, color: MUSIC },
  artist: { name: "Artist", icon: MicVocal, color: MUSIC },
  playlist: { name: "Playlist", icon: ListMusic, color: MUSIC },
  workout: { name: "Workout", icon: Dumbbell, color: TRAINING },
  routine: { name: "Routine", icon: ClipboardList, color: TRAINING },
  activity: { name: "Activity", icon: Timer, color: TRAINING },
  measurement: { name: "Measurement", icon: Scale, color: LIBRARY },
  meal: { name: "Meal", icon: Utensils, color: FOOD },
  food: { name: "Food", icon: Apple, color: FOOD },
  transaction: { name: "Transaction", icon: Receipt, color: MONEY },
  budget: { name: "Budget", icon: PiggyBank, color: MONEY },
  money_account: { name: "Account", icon: Wallet, color: MONEY },
}

export function typeName(type: string): string {
  return KINDS[type as MediaKind]?.label ?? COLLECTIONS[type as CollectionKind]?.label ?? others[type]?.name ?? type
}

export function typeIcon(type: string): LucideIcon {
  return KINDS[type as MediaKind]?.icon ?? COLLECTIONS[type as CollectionKind]?.icon ?? others[type]?.icon ?? FileText
}

export function typeColor(type: string): string {
  if (type === "album") return MUSIC
  if (type === "recipe") return FOOD
  if (type in KINDS) return LIBRARY
  return others[type]?.color ?? PLAIN
}
