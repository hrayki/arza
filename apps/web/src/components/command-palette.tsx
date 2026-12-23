import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import {
  CalendarPlus,
  CircleCheckBig,
  FolderPlus,
  Keyboard,
  Moon,
  Newspaper,
  SquarePen,
  ChevronRight,
  X,
  type LucideIcon,
} from "lucide-react"
import { parseISO } from "date-fns"
import { useEffect, useEffectEvent, useRef, useState, type ReactNode } from "react"
import { api, unwrap } from "@/api/client"
import { useSearch } from "@/api/hooks"
import { keys } from "@/api/keys"
import type { Entity, EntityType, TitleKind } from "@/api/schema"
import { find, useFinding } from "@/components/finding"
import { mediaDoors, sections, usePlaces } from "@/components/places"
import { Sideways } from "@/components/sideways"
import { Snippet } from "@/components/snippet"
import { Command, CommandDialog, CommandGroup, CommandInput, CommandItem, CommandList, CommandShortcut } from "@/components/ui/command"
import { useAdding } from "@/features/adding/adding"
import { arrange, best, linkIn, type Group } from "@/features/adding/arrange"
import { useStarters } from "@/features/adding/starters"
import { useWays } from "@/features/adding/ways"
import { KINDS } from "@/features/library/kinds"
import { settingParts, settingRows } from "@/features/settings/rows"
import { parseQuickAdd } from "@/features/tasks/quick-add"
import { readsMore, Understood } from "@/features/tasks/understood"
import { useOpenEntity } from "@/lib/open-entity"
import { toggleTheme } from "@/lib/theme"
import { lookOf } from "@/lib/type-icon"
import { cn } from "@/lib/utils"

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
const asksFor = 60

type Part = "notes" | "calendar" | "articles" | "media" | "music" | "files"

const parts: { id: Part; label: string; types: EntityType[] }[] = [
  { id: "notes", label: "Notes", types: ["note", "folder"] },
  { id: "calendar", label: "Calendar", types: ["task", "event"] },
  { id: "articles", label: "Articles", types: ["article"] },
  { id: "media", label: "Media", types: ["movie", "show", "book", "game", "podcast", "series", "episode"] },
  { id: "music", label: "Music", types: ["track", "album", "artist", "playlist"] },
  { id: "files", label: "Files", types: ["file", "file_folder"] },
]

const partOf = (item: Entity) => parts.find((p) => p.types.includes(item.type)) ?? parts[0]

type Offer = {
  key: string
  label: string
  words?: string
  stays?: boolean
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

type Finds = { heading: string; items: Entity[]; more?: Offer }

function useOffers(typed: string, finds: Finds[], onTask: () => void, onHelp: () => void): Group<Offer>[] {
  const navigate = useNavigate()
  const openEntity = useOpenEntity()
  const places = usePlaces()
  const adding = useAdding()
  const start = useStarters()
  const makes = useWays(onTask)

  const link = linkIn(typed)
  const isSaved = (item: Entity) => item.type === "article" && link !== undefined && item.metadata.provider_id === withoutHash(link)
  const found = finds.flatMap(({ items }) => items)
  const offerOf = (item: Entity): Offer => {
    const { name, icon, color } = lookOf(item.type)
    return {
      key: item.id,
      label: isSaved(item) ? typed : item.title || "Untitled",
      text: isSaved(item) && <span className="truncate">{item.title}</span>,
      icon,
      color,
      under: item.snippet && <Snippet text={item.snippet} />,
      hint: typed && `${name}s` === partOf(item).label ? undefined : name,
      run: () => void openEntity(item),
    }
  }
  const pages = [...places, ...mediaDoors, ...sections].map(({ to, label, icon }): Offer => ({
    key: to,
    label,
    icon,
    run: () => void navigate({ to }),
  }))
  const others: Offer[] = [
    { key: "new folder", label: "New folder for notes", icon: FolderPlus, run: () => adding.folder("New folder") },
    { key: "theme", label: "Light or dark", words: "theme colour mode", icon: Moon, run: toggleTheme },
    { key: "keyboard", label: "Keyboard shortcuts", icon: Keyboard, hint: "?", run: onHelp },
  ]
  const settings = settingRows
    .filter(({ id }) => id !== "theme" && id !== "keyboard")
    .map(({ id, part, label, words }): Offer => ({
      key: `setting ${id}`,
      label,
      words: `${words} settings`,
      icon: settingParts.find((p) => p.id === part)!.icon,
      hint: "Settings",
      run: () => void navigate({ to: "/settings", search: { at: id } }),
    }))
  if (!typed)
    return [
      { heading: "Add", rows: makes },
      { heading: "Lately", rows: found.map(offerOf) },
      { heading: "More", rows: others },
    ].filter((group) => group.rows.length > 0)

  const task = parseQuickAdd(typed)
  const { due_date, due_time } = task.properties
  return arrange(typed, readsMore(task), {
    pages,
    commands: [...makes, ...others, ...settings],
    found: finds.map(({ heading, items, more }) => ({ heading, rows: [...items.map(offerOf), ...(more ? [more] : [])] })),
    article:
      link && !found.some(isSaved)
        ? {
            key: "article",
            label: "Save this article",
            icon: Newspaper,
            color: "var(--slate)",
            under: link,
            run: () => adding.article(link),
          }
        : undefined,
    task: {
      key: "task named",
      label: "Task",
      icon: CircleCheckBig,
      color: "var(--event)",
      text: <span className="truncate">New task “{task.title}”</span>,
      under: readsMore(task) && (
        <span className="mt-0.5 flex flex-wrap gap-1.5">
          <Understood task={task} />
        </span>
      ),
      run: () => adding.task(typed),
    },
    note: { key: "note named", label: "Note", icon: SquarePen, color: "var(--chart-3)", run: () => adding.note(typed) },
    event: {
      key: "event named",
      label: "Event",
      icon: CalendarPlus,
      color: "var(--event)",
      run: () =>
        start.event({
          kind: "new",
          day: due_date ? parseISO(due_date) : new Date(),
          start: due_time ? parseISO(`${due_date}T${due_time}`) : undefined,
          typed: { title: task.title, repeat: task.properties.repeat, repeatEvery: task.properties.repeat_every },
        }),
    },
    lookUps: link
      ? []
      : lookedUp.map((kind) => ({
          key: `look up ${kind}`,
          label: KINDS[kind].label,
          icon: KINDS[kind].icon,
          color: "var(--indigo)",
          run: () => start.lookUp(kind, typed),
        })),
  })
}

export function CommandPalette({ onHelp }: { onHelp: () => void }) {
  const finding = useFinding()
  const close = () => find(null)
  return (
    <CommandDialog
      open={finding !== null}
      onOpenChange={(open) => !open && close()}
      title="Search or add"
      description="Find something in Arza, add something to it, or go to a page"
      className="sm:max-w-2xl"
    >
      {finding && (
        <Palette
          key={finding.task ? "task" : "all"}
          taskOnly={finding.task === true}
          words={finding.words}
          onTask={() => find({ words: "", task: true })}
          onLeaveTask={() => find({ words: "" })}
          onHelp={onHelp}
          onDone={close}
        />
      )}
    </CommandDialog>
  )
}

function Palette({
  taskOnly,
  words,
  onTask,
  onLeaveTask,
  onHelp,
  onDone,
}: {
  taskOnly: boolean
  words: string
  onTask: () => void
  onLeaveTask: () => void
  onHelp: () => void
  onDone: () => void
}) {
  const start = useStarters()
  const [query, setQuery] = useState(words)
  const [asked, setAsked] = useState(words)
  const [part, setPart] = useState<Part | null>(null)
  const [picked, setPicked] = useState<string | null>(null)
  const [waiting, setWaiting] = useState(false)
  const moved = useRef(false)
  const typed = query.trim()
  const search = useSearch(asked, [], !taskOnly && !!asked, asksFor)
  const only = parts.find((p) => p.id === part)
  const whole = useSearch(asked, only?.types, !!only && !!asked, asksFor)
  const lately = useQuery({
    queryKey: keys.lately,
    queryFn: () => unwrap(api.GET("/api/v1/entities", { params: { query: { type: latelyTypes, limit: 8 } } })),
    enabled: !typed && !taskOnly,
  })
  const settled =
    !typed || taskOnly || (asked === typed && (search.fetchStatus !== "fetching" || (!search.isPlaceholderData && !!search.data)))
  const hits = search.data ?? []
  const counted = hits.length < asksFor
  const allOf = ({ id, label }: (typeof parts)[number], all: number): Offer => ({
    key: `all ${id}`,
    label: counted ? `All ${all} in ${label}` : `More in ${label}`,
    icon: ChevronRight,
    stays: true,
    run: () => setPart(id),
  })
  const finds: Finds[] = !typed
    ? [{ heading: "Lately", items: lately.data ?? [] }]
    : only
      ? [{ heading: only.label, items: whole.data ?? [] }]
      : best(hits, partOf).map(({ part, items, all }) => ({
          heading: part.label,
          items,
          more: all > items.length || !counted ? allOf(part, all) : undefined,
        }))
  const all = useOffers(typed, finds, onTask, onHelp)
  const groups = taskOnly
    ? all
        .map((group) => ({ ...group, rows: group.rows.filter((row) => row.key === "task named") }))
        .filter((group) => group.rows.length > 0)
    : only
      ? all.filter((group) => group.heading === only.label)
      : all
  const rows = groups.flatMap((group) => group.rows)
  const at = rows.some((row) => row.key === picked) ? picked : (rows[0]?.key ?? null)

  useEffect(() => {
    const t = setTimeout(() => setAsked(typed), settles)
    return () => clearTimeout(t)
  }, [typed])

  const run = (offer: Offer) => {
    if (offer.key !== "task" && !offer.stays) onDone()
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
        if (!(e.target instanceof HTMLInputElement)) return
        if (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Home" || e.key === "End") moved.current = true
        if (e.key === "Enter" && !settled && !moved.current && !e.nativeEvent.isComposing) {
          e.preventDefault()
          e.stopPropagation()
          setWaiting(true)
        }
        if (e.key === "Backspace" && !query) {
          if (only) setPart(null)
          else if (taskOnly) onLeaveTask()
        }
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
          if (!next.trim()) setPart(null)
        }}
        onPaste={(e) => {
          if (!e.clipboardData.files.length) return
          e.preventDefault()
          onDone()
          start.upload(e.clipboardData.files)
        }}
        enterKeyHint={taskOnly ? "done" : "go"}
        placeholder={taskOnly ? "What needs doing?" : only ? `Find in ${only.label}` : "Find anything, or add it"}
        before={
          only && (
            <button
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => setPart(null)}
              aria-label={`Only ${only.label}. Look in everything`}
              title="Look in everything"
              className="flex h-7 shrink-0 items-center gap-1 rounded-full bg-foreground pr-2 pl-3 text-[13px] text-background max-md:h-9"
            >
              {only.label}
              <X className="size-3.5" />
            </button>
          )
        }
      />
      <CommandList key={part ?? "all"} className={cn("max-h-[min(34rem,68dvh)]", typed && "scroll-pb-20 max-sm:scroll-pb-40")}>
        {!typed && (
          <p className="px-4 pt-3 pb-1 text-[13px] text-muted-foreground">
            {taskOnly
              ? "Like “Pay rent tomorrow 9am”: a date, a time or “every monday” in it is understood."
              : "Type to find something, or to add it: a task like “Pay rent tomorrow”, a note’s name, or a link to an article."}
          </p>
        )}
        {typed && !taskOnly && settled && groups.every((group) => group.inRow) && (
          <p className="px-4 pt-3 pb-1 text-[13px] text-muted-foreground">
            {only ? `Nothing in ${only.label} by that name.` : "Nothing in your library by that name."}
          </p>
        )}
        {groups
          .filter((group) => !group.inRow)
          .map((group) => (
            <CommandGroup key={group.heading} heading={group.heading}>
              <div className={cn(!typed && group.heading === "Add" && "sm:grid sm:grid-cols-2")}>
                {group.rows.map((offer) => (
                  <Line key={offer.key} offer={offer} onSelect={() => run(offer)} />
                ))}
              </div>
            </CommandGroup>
          ))}
        <div className="sticky bottom-0 bg-popover not-first:border-t empty:hidden sm:flex">
          {groups
            .filter((group) => group.inRow)
            .map((group) => (
              <CommandGroup key={group.heading} heading={group.heading} className="!py-0.5 sm:shrink-0 sm:last:min-w-0 sm:last:shrink">
                <Sideways className="gap-1.5 px-2 pb-1.5 sm:gap-1">
                  {group.rows.map((offer) => (
                    <CommandItem
                      key={offer.key}
                      value={offer.key}
                      onSelect={() => run(offer)}
                      className="shrink-0 gap-1.5 rounded-full border !px-2.5 !py-1 text-[13px] sm:!px-2 data-[selected=true]:border-foreground max-md:min-h-10"
                    >
                      <offer.icon className="!size-3.5" style={{ color: offer.color }} />
                      {offer.label}
                    </CommandItem>
                  ))}
                </Sideways>
              </CommandGroup>
            ))}
        </div>
      </CommandList>
    </Command>
  )
}

function Line({ offer, onSelect }: { offer: Offer; onSelect: () => void }) {
  return (
    <CommandItem value={offer.key} onSelect={onSelect} className={cn("gap-3 max-md:min-h-11", offer.stays && "text-muted-foreground")}>
      <offer.icon className="opacity-70" style={offer.color ? { color: offer.color, opacity: 1 } : undefined} />
      <div className="flex min-w-0 flex-col">
        {offer.text || <span className="truncate">{offer.label}</span>}
        {offer.under && <span className="truncate text-[13px] text-muted-foreground">{offer.under}</span>}
      </div>
      {offer.hint && <CommandShortcut>{offer.hint}</CommandShortcut>}
    </CommandItem>
  )
}
