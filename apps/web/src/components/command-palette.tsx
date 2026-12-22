import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import {
  CalendarPlus,
  CircleCheckBig,
  FolderPlus,
  History,
  KeyRound,
  Moon,
  Newspaper,
  Plus,
  Settings,
  SquarePen,
  Upload,
  type LucideIcon,
} from "lucide-react"
import { parseISO } from "date-fns"
import { lazy, Suspense, useEffect, useEffectEvent, useRef, useState, type ReactNode } from "react"
import { api, unwrap } from "@/api/client"
import { useSearch } from "@/api/hooks"
import { keys } from "@/api/keys"
import type { Entity, EntityType, TitleKind } from "@/api/schema"
import { mediaDoors, usePlaces } from "@/components/places"
import { Snippet } from "@/components/snippet"
import { Command, CommandDialog, CommandGroup, CommandInput, CommandItem, CommandList, CommandShortcut } from "@/components/ui/command"
import { useAdding } from "@/features/adding/adding"
import { arrange, linkIn, type Group } from "@/features/adding/arrange"
import type { EventTarget } from "@/features/calendar/event-dialog"
import { pickedFromInput } from "@/features/files/api"
import { useUpload } from "@/features/files/uploads"
import { KINDS } from "@/features/library/kinds"
import { useNewNote } from "@/features/notes/new-note"
import { parseQuickAdd } from "@/features/tasks/quick-add"
import { readsMore, Understood } from "@/features/tasks/understood"
import { useOpenEntity } from "@/lib/open-entity"
import { toggleTheme } from "@/lib/theme"
import { lookOf } from "@/lib/type-icon"

const EventDialog = lazy(() => import("@/features/calendar/event-dialog").then((m) => ({ default: m.EventDialog })))
const AddTitleDialog = lazy(() => import("@/features/library/add-title-dialog").then((m) => ({ default: m.AddTitleDialog })))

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

const lookedUp: TitleKind[] = ["movie", "show", "book", "game", "podcast"]
const settles = 120

type Offer = {
  key: string
  label: string
  icon: LucideIcon
  color?: string
  text?: ReactNode
  under?: ReactNode
  hint?: string
  run: () => void
}

function withoutHash(link: string) {
  const address = new URL(link)
  address.hash = ""
  return address.href
}

function useOffers(typed: string, found: Entity[], start: Starters): Group<Offer>[] {
  const navigate = useNavigate()
  const openEntity = useOpenEntity()
  const places = usePlaces()
  const adding = useAdding()
  const newNote = useNewNote()

  const link = linkIn(typed)
  const isSaved = (item: Entity) => item.type === "article" && link !== undefined && item.metadata.provider_id === withoutHash(link)
  const items = found.map((item): Offer => {
    const { name, icon, color } = lookOf(item.type)
    return {
      key: item.id,
      label: isSaved(item) ? typed : item.title || "Untitled",
      text: isSaved(item) && <span className="truncate">{item.title}</span>,
      icon,
      color,
      under: item.snippet && <Snippet text={item.snippet} />,
      hint: name,
      run: () => void openEntity(item),
    }
  })
  const pages: Offer[] = [
    ...[...places, ...mediaDoors].map(({ to, label, icon }) => ({ key: to, label, icon, run: () => void navigate({ to }) })),
    { key: "/settings", label: "Settings", icon: Settings, run: () => void navigate({ to: "/settings" }) },
    { key: "/activity", label: "Recent activity", icon: History, run: () => void navigate({ to: "/activity" }) },
  ]
  const makes: Offer[] = [
    { key: "new note", label: "New note", icon: SquarePen, hint: "Alt N", run: () => void newNote() },
    { key: "new task", label: "New task", icon: CircleCheckBig, run: start.task },
    { key: "new event", label: "New event", icon: CalendarPlus, run: () => start.event({ kind: "new", day: new Date() }) },
    { key: "upload", label: "Upload files", icon: Upload, run: start.upload },
    { key: "add title", label: "Add a movie, show, book, game or podcast", icon: Plus, run: () => start.lookUp("movie", "") },
    { key: "add article", label: "Save an article", icon: Newspaper, run: () => start.lookUp("article", "") },
  ]
  const others: Offer[] = [
    { key: "new folder", label: "New folder for notes", icon: FolderPlus, run: () => adding.folder("New folder") },
    { key: "theme", label: "Light or dark", icon: Moon, run: toggleTheme },
    { key: "connect", label: "Connect an AI client", icon: KeyRound, run: () => void navigate({ to: "/settings", search: { tab: "ai" } }) },
  ]
  if (!typed)
    return [
      { heading: "Add", rows: makes },
      { heading: "Lately", rows: items },
      { heading: "More", rows: others },
    ].filter((group) => group.rows.length > 0)

  const task = parseQuickAdd(typed)
  const { due_date, due_time } = task.properties
  const named = (what: string, name: string) => (
    <span className="truncate">
      {what} “{name}”
    </span>
  )
  return arrange(typed, readsMore(task), {
    pages,
    commands: [...makes, ...others],
    found: items,
    article:
      link && !found.some(isSaved)
        ? { key: "article", label: "Save article", icon: Newspaper, text: "Save article", under: link, run: () => adding.article(link) }
        : undefined,
    task: {
      key: "task named",
      label: task.title,
      icon: CircleCheckBig,
      text: named("New task", task.title),
      under: readsMore(task) && (
        <span className="mt-0.5 flex flex-wrap gap-1.5">
          <Understood task={task} />
        </span>
      ),
      run: () => adding.task(typed),
    },
    others: [
      { key: "note named", label: typed, icon: SquarePen, text: named("New note", typed), run: () => adding.note(typed) },
      {
        key: "event named",
        label: typed,
        icon: CalendarPlus,
        text: named("New event", task.title),
        run: () =>
          start.event({
            kind: "new",
            day: due_date ? parseISO(due_date) : new Date(),
            start: due_time ? parseISO(`${due_date}T${due_time}`) : undefined,
            typed: { title: task.title, repeat: task.properties.repeat, repeatEvery: task.properties.repeat_every },
          }),
      },
    ],
    lookUps: link
      ? []
      : lookedUp.map((kind) => ({
          key: `look up ${kind}`,
          label: KINDS[kind].label,
          icon: KINDS[kind].icon,
          text: named(KINDS[kind].label, typed),
          run: () => start.lookUp(kind, typed),
        })),
  })
}

type Starters = {
  task: () => void
  event: (target: EventTarget) => void
  upload: () => void
  lookUp: (kind: TitleKind, words: string) => void
}

export function CommandPalette({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const [lookUp, setLookUp] = useState<{ kind: TitleKind; words: string } | null>(null)
  const [event, setEvent] = useState<EventTarget | null>(null)
  const [taskOnly, setTaskOnly] = useState(false)
  const files = useRef<HTMLInputElement>(null)
  const send = useUpload()
  const adding = useAdding()
  const close = () => {
    setTaskOnly(false)
    onOpenChange(false)
  }
  const upload = (picked: FileList) => {
    close()
    send(pickedFromInput(picked))
  }
  return (
    <>
      <CommandDialog
        open={open}
        onOpenChange={(next) => (next ? onOpenChange(true) : close())}
        title="Search or add"
        description="Find something in Arza, add something to it, or go to a page"
        className="sm:max-w-xl"
      >
        <Palette
          key={taskOnly ? "task" : "all"}
          taskOnly={taskOnly}
          onLeaveTask={() => setTaskOnly(false)}
          onFiles={upload}
          onDone={close}
          start={{
            task: () => setTaskOnly(true),
            event: setEvent,
            upload: () => files.current?.click(),
            lookUp: (kind, words) => setLookUp({ kind, words }),
          }}
        />
      </CommandDialog>
      <input
        ref={files}
        type="file"
        multiple
        className="hidden"
        onChange={(e) => {
          if (e.target.files?.length) upload(e.target.files)
          e.target.value = ""
        }}
      />
      <Suspense>
        {lookUp && <AddTitleDialog kind={lookUp.kind} words={lookUp.words} onClose={() => setLookUp(null)} />}
        {event && <EventDialog target={event} onClose={() => setEvent(null)} onAdded={adding.confirm} />}
      </Suspense>
    </>
  )
}

function Palette({
  taskOnly,
  onLeaveTask,
  onFiles,
  onDone,
  start,
}: {
  taskOnly: boolean
  onLeaveTask: () => void
  onFiles: (files: FileList) => void
  onDone: () => void
  start: Starters
}) {
  const [query, setQuery] = useState("")
  const [asked, setAsked] = useState("")
  const [picked, setPicked] = useState<string | null>(null)
  const [waiting, setWaiting] = useState(false)
  const moved = useRef(false)
  const typed = query.trim()
  const search = useSearch(asked, [], !taskOnly && !!asked)
  const lately = useQuery({
    queryKey: keys.lately,
    queryFn: () => unwrap(api.GET("/api/v1/entities", { params: { query: { type: latelyTypes, limit: 8 } } })),
    enabled: !typed && !taskOnly,
  })
  const settled =
    !typed || taskOnly || (asked === typed && (search.fetchStatus !== "fetching" || (!search.isPlaceholderData && !!search.data)))
  const found = typed ? (search.data ?? []) : (lately.data ?? [])
  const all = useOffers(typed, found, start)
  const groups = taskOnly
    ? all
        .map((group) => ({ ...group, rows: group.rows.filter((row) => row.key === "task named") }))
        .filter((group) => group.rows.length > 0)
    : all
  const rows = groups.flatMap((group) => group.rows)
  const at = rows.some((row) => row.key === picked) ? picked : (rows[0]?.key ?? null)

  useEffect(() => {
    const t = setTimeout(() => setAsked(typed), settles)
    return () => clearTimeout(t)
  }, [typed])

  const run = (offer: Offer) => {
    if (offer.key !== "new task") onDone()
    offer.run()
  }

  const runFirst = useEffectEvent(() => {
    if (rows[0]) run(rows[0])
  })
  useEffect(() => {
    if (!waiting || !settled) return
    setWaiting(false)
    runFirst()
  }, [waiting, settled])

  return (
    <Command
      shouldFilter={false}
      value={at ?? ""}
      onValueChange={(key) => {
        if (moved.current) setPicked(key)
      }}
      onPointerMove={() => (moved.current = true)}
      onKeyDownCapture={(e) => {
        if (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Home" || e.key === "End") moved.current = true
        if (e.key === "Enter" && !settled && !moved.current && !e.nativeEvent.isComposing) {
          e.preventDefault()
          e.stopPropagation()
          setWaiting(true)
        }
        if (e.key === "Backspace" && taskOnly && !query) onLeaveTask()
      }}
    >
      <CommandInput
        autoFocus
        value={query}
        onValueChange={(next) => {
          moved.current = false
          setPicked(null)
          setWaiting(false)
          setQuery(next)
        }}
        onPaste={(e) => {
          if (!e.clipboardData.files.length) return
          e.preventDefault()
          onFiles(e.clipboardData.files)
        }}
        enterKeyHint={taskOnly ? "done" : "go"}
        placeholder={taskOnly ? "What needs doing?" : "Find anything, or add it"}
      />
      <CommandList className="max-h-[min(27.5rem,60dvh)]">
        {!typed && (
          <p className="px-4 pt-3 pb-1 text-xs text-muted-foreground">
            {taskOnly
              ? "Like “Pay rent tomorrow 9am”: a date, a time or “every monday” in it is understood."
              : "Type to find something, or to add it: a task like “Pay rent tomorrow”, a note's name, or a link to an article."}
          </p>
        )}
        {groups.map((group, i) => (
          <CommandGroup key={`${group.heading} ${i}`} heading={group.heading}>
            {group.rows.map((offer) => (
              <CommandItem key={offer.key} value={offer.key} onSelect={() => run(offer)} className="max-md:min-h-11">
                <offer.icon className="opacity-70" style={offer.color ? { color: offer.color, opacity: 1 } : undefined} />
                <div className="flex min-w-0 flex-col">
                  {offer.text || <span className="truncate">{offer.label}</span>}
                  {offer.under && <span className="truncate text-xs text-muted-foreground">{offer.under}</span>}
                </div>
                {offer.hint && <CommandShortcut>{offer.hint}</CommandShortcut>}
              </CommandItem>
            ))}
          </CommandGroup>
        ))}
      </CommandList>
    </Command>
  )
}
