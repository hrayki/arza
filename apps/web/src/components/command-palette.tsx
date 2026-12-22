import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { CalendarPlus, CircleCheckBig, FolderPlus, History, KeyRound, Moon, Plus, Settings, type LucideIcon } from "lucide-react"
import { useEffect, useState } from "react"
import { api, unwrap } from "@/api/client"
import { useCreateEntity, useSearch } from "@/api/hooks"
import type { EntityType } from "@/api/schema"
import { mediaDoors, usePlaces } from "@/components/places"
import { CommandDialog, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList, CommandShortcut } from "@/components/ui/command"
import { AddTitleDialog } from "@/features/library/add-title-dialog"
import { useNewNote } from "@/features/notes/new-note"
import { parseQuickAdd } from "@/features/tasks/api"
import { useOpenEntity } from "@/lib/open-entity"
import { toggleTheme } from "@/lib/theme"
import { lookOf } from "@/lib/type-icon"

const latelyTypes: EntityType[] = [
  "note",
  "task",
  "event",
  "file",
  "movie",
  "show",
  "book",
  "game",
  "podcast",
  "article",
  "series",
  "album",
  "playlist",
]

type Action = { key: string; label: string; icon: LucideIcon; hint?: string; run: () => void }

/** Search: what's in the library by its words, any page by its name, and the few things made from here. */
export function CommandPalette({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const [query, setQuery] = useState("")
  const [debounced, setDebounced] = useState("")
  const navigate = useNavigate()
  const openEntity = useOpenEntity()
  const create = useCreateEntity()
  const places = usePlaces()
  const trimmed = query.trim()
  const { data: found = [] } = useSearch(debounced, [], open && !!debounced.trim())
  const { data: lately = [] } = useQuery({
    queryKey: ["lately"],
    queryFn: () => unwrap(api.GET("/api/v1/entities", { params: { query: { type: latelyTypes, limit: 8 } } })),
    enabled: open && !trimmed,
  })
  const results = trimmed ? found : lately
  const [addOpen, setAddOpen] = useState(false)

  useEffect(() => {
    const t = setTimeout(() => setDebounced(query), 120)
    return () => clearTimeout(t)
  }, [query])

  useEffect(() => {
    if (!open) setQuery("")
  }, [open])

  const run = (fn: () => void) => {
    onOpenChange(false)
    fn()
  }

  const newUntitled = useNewNote()
  const newNote = async (title = "") => {
    if (!title) return void newUntitled()
    const e = await create.mutateAsync({ type: "note", title, body: "" })
    navigate({ to: "/notes/$noteId", params: { noteId: e.id } })
  }

  const words = trimmed.toLowerCase().split(/\s+/).filter(Boolean)
  const named = (label: string) => words.every((w) => label.toLowerCase().includes(w))

  const pages: Action[] = [
    ...places.map((p) => ({ key: p.id, label: p.label, icon: p.icon, run: () => navigate({ to: p.to }) })),
    ...mediaDoors.map((d) => ({ key: d.to, label: d.label, icon: d.icon, run: () => navigate({ to: d.to }) })),
    { key: "/settings", label: "Settings", icon: Settings, run: () => navigate({ to: "/settings" }) },
    { key: "/activity", label: "Recent activity", icon: History, run: () => navigate({ to: "/activity" }) },
  ]
  const makes: Action[] = [
    { key: "new-note", label: "New note", icon: Plus, hint: "Alt N", run: () => void newNote() },
    { key: "new-folder", label: "New folder", icon: FolderPlus, run: () => create.mutate({ type: "folder", title: "New folder" }) },
    { key: "new-event", label: "New event", icon: CalendarPlus, run: () => navigate({ to: "/calendar", search: { create: true } }) },
    { key: "new-task", label: "New task", icon: CircleCheckBig, run: () => navigate({ to: "/calendar", search: { tasks: "upcoming" } }) },
    { key: "add-title", label: "Add a movie, show or book", icon: Plus, run: () => setAddOpen(true) },
    { key: "theme", label: "Light or dark", icon: Moon, run: toggleTheme },
    { key: "connect-ai", label: "Connect an AI client", icon: KeyRound, run: () => navigate({ to: "/settings", search: { tab: "ai" } }) },
  ]
  const goTo = trimmed ? pages.filter((a) => named(a.label)) : []
  const commands = trimmed ? makes.filter((a) => named(a.label)) : makes
  const fresh = debounced.trim() === trimmed

  const item = (a: Action) => (
    <CommandItem key={a.key} value={a.key} onSelect={() => run(a.run)}>
      <a.icon className="opacity-60" />
      {a.label}
      {a.hint && <CommandShortcut>{a.hint}</CommandShortcut>}
    </CommandItem>
  )

  return (
    <>
      <CommandDialog
        open={open}
        onOpenChange={onOpenChange}
        shouldFilter={false}
        title="Search"
        description="Find something in Arza, or go to a page"
        className="sm:max-w-xl"
      >
        <CommandInput value={query} onValueChange={setQuery} placeholder="Find anything, or go to a page…" />
        <CommandList className="max-h-[440px]">
          {fresh && <CommandEmpty>Nothing by those words.</CommandEmpty>}
          {goTo.length > 0 && <CommandGroup heading="Go to">{goTo.map(item)}</CommandGroup>}
          {results.length > 0 && (
            <CommandGroup heading={trimmed ? "In your library" : "Lately"}>
              {results.map((r) => {
                const { name, icon: Icon, color } = lookOf(r.type)
                return (
                  <CommandItem key={r.id} value={r.id} onSelect={() => run(() => openEntity(r))}>
                    <Icon style={{ color }} />
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate">{r.title || "Untitled"}</span>
                      {r.snippet && <span className="truncate text-xs text-muted-foreground">{r.snippet.replace(/\*\*/g, "")}</span>}
                    </div>
                    <CommandShortcut>{name}</CommandShortcut>
                  </CommandItem>
                )
              })}
            </CommandGroup>
          )}
          {(commands.length > 0 || trimmed) && (
            <CommandGroup heading="Make">
              {trimmed && (
                <CommandItem value="create-named" onSelect={() => run(() => void newNote(trimmed))}>
                  <Plus className="opacity-60" />
                  <span className="truncate">New note “{trimmed}”</span>
                </CommandItem>
              )}
              {trimmed && (
                <CommandItem
                  value="task-named"
                  onSelect={() =>
                    run(async () => {
                      const t = parseQuickAdd(trimmed)
                      const e = await create.mutateAsync({ type: "task", title: t.title, properties: t.properties })
                      navigate({ to: "/calendar", search: { tasks: "upcoming", task: e.id } })
                    })
                  }
                >
                  <CircleCheckBig className="opacity-60" />
                  <span className="truncate">New task “{trimmed}”</span>
                </CommandItem>
              )}
              {commands.map(item)}
            </CommandGroup>
          )}
        </CommandList>
      </CommandDialog>
      <AddTitleDialog open={addOpen} onOpenChange={setAddOpen} />
    </>
  )
}
