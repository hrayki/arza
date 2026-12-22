import { CalendarPlus, CircleCheckBig, Clapperboard, Newspaper, SquarePen, Upload, type LucideIcon } from "lucide-react"
import { useStarters } from "@/features/adding/starters"
import { useNewNote } from "@/features/notes/new-note"

export type Way = { key: string; label: string; icon: LucideIcon; color: string; hint?: string; words?: string; run: () => void }

export function useWays(onTask: () => void): Way[] {
  const start = useStarters()
  const newNote = useNewNote()
  return [
    { key: "note", label: "New note", icon: SquarePen, color: "var(--chart-3)", hint: "Alt N", run: () => void newNote() },
    { key: "task", label: "New task", icon: CircleCheckBig, color: "var(--event)", run: onTask },
    {
      key: "event",
      label: "New event",
      icon: CalendarPlus,
      color: "var(--event)",
      run: () => start.event({ kind: "new", day: new Date() }),
    },
    { key: "upload", label: "Upload files", icon: Upload, color: "var(--ochre)", run: start.pickFiles },
    {
      key: "title",
      label: "Add a movie, show, book…",
      words: "new game podcast media title film tv",
      icon: Clapperboard,
      color: "var(--indigo)",
      run: () => start.lookUp("movie", ""),
    },
    { key: "article", label: "Save an article", icon: Newspaper, color: "var(--slate)", run: () => start.lookUp("article", "") },
  ]
}
