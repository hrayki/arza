import { Link, Outlet, useNavigate, useRouter, useRouterState } from "@tanstack/react-router"
import { useQuery } from "@tanstack/react-query"
import { formatDistanceToNow } from "date-fns"
import { ChevronDown, NotebookPen, Plus, Search } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { api, unwrap } from "@/api/client"
import { useTree } from "@/api/hooks"
import { CommandPalette } from "@/components/command-palette"
import { Page, PageHeader } from "@/components/page"
import { PhoneSheet } from "@/components/phone-sheet"
import { Reminders } from "@/components/reminders"
import { UpdateButton } from "@/components/update-button"
import { usePageName, usePlace, usePlaces, type PlaceId } from "@/components/places"
import { PlaceMap, Rail, toggleRail, YouMenu } from "@/components/rail"
import { Seal } from "@/components/seal"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { preloadEditor } from "@/features/editor/lazy-editor"
import { UploadBar } from "@/features/files/upload-bar"
import { PlayerBar } from "@/features/music/player-bar"
import { WorkoutBar } from "@/features/training/workout-bar"
import { useNewNote } from "@/features/notes/new-note"
import { NoteTree } from "@/features/notes/note-tree"
import { usePageTitle } from "@/lib/document-title"
import { useLiveUpdates } from "@/lib/live-updates"
import { useDefaultTimeZone } from "@/lib/time-zone"
import { useIsMobile, useTyping } from "@/lib/use-mobile"
import { cn } from "@/lib/utils"

/**
 * The frame around every page. On a wide screen a list of Arza's places and their pages stands beside the page; on a
 * phone the places are the bar at the bottom, and the page's name at the top opens the same list.
 */
export function AppShell() {
  const newNote = useNewNote()
  const mobile = useIsMobile()
  const typing = useTyping()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const [finding, setFinding] = useState(false)
  const [map, setMap] = useState(false)
  const name = usePageName()
  const { doors, active } = usePlace()
  usePageTitle(active && active !== doors[0] ? active.label : name)
  useLiveUpdates()
  useDefaultTimeZone()

  useEffect(() => setMap(false), [path])

  const router = useRouter()
  useEffect(() => {
    const pages = window.setTimeout(() => {
      for (const route of Object.values(router.routesById)) void router.loadRouteChunk(route)?.catch(() => {})
    }, 1500)
    const editor = window.setTimeout(preloadEditor, 4000)
    return () => {
      window.clearTimeout(pages)
      window.clearTimeout(editor)
    }
  }, [router])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault()
        setFinding((f) => !f)
        return
      }
      if ((e.metaKey || e.ctrlKey) && e.key === "\\") {
        e.preventDefault()
        toggleRail()
        return
      }
      if (!e.altKey || e.ctrlKey || e.metaKey) return
      if (e.code === "KeyN") {
        e.preventDefault()
        void newNote()
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [newNote])

  const swipe = useDoorSwipe()
  const search = () => setFinding(true)

  if (mobile) {
    return (
      <div className="flex h-full flex-col pt-[env(safe-area-inset-top)] print:block print:h-auto">
        <MobileTop onSearch={search} onMap={() => setMap(true)} />
        <main className="relative min-h-0 flex-1" {...swipe}>
          <Outlet />
        </main>
        {!typing && <WorkoutBar />}
        {!typing && <UploadBar compact />}
        {!typing && <PlayerBar compact />}
        {!typing && <MobileBar />}
        {map && (
          <PhoneSheet
            fit
            label="Go to"
            onClose={() => setMap(false)}
            bar={(close) => (
              <div className="flex h-12 items-center px-5 pt-2">
                <span className="font-serif text-xl font-medium">Go to</span>
                <button onClick={close} aria-label="Close" className={cn(headButton, "ml-auto")}>
                  <ChevronDown className="size-5" />
                </button>
              </div>
            )}
          >
            <PlaceMap onGo={() => setMap(false)} />
          </PhoneSheet>
        )}
        <CommandPalette open={finding} onOpenChange={setFinding} />
      </div>
    )
  }

  return (
    <div className="flex h-full print:block print:h-auto">
      <Rail onSearch={search} />
      <div className="relative flex min-w-0 flex-1 flex-col print:block">
        <main className="min-h-0 flex-1">
          <Outlet />
        </main>
        <UploadBar />
        <PlayerBar />
      </div>
      <CommandPalette open={finding} onOpenChange={setFinding} />
    </div>
  )
}

// What a sideways swipe must leave alone: anything typed in and what has a swipe of its own (the phone's month) refuse
// it outright; a row that scrolls sideways takes it for as long as it can still scroll that way, so a shelf at its
// end lets the page turn.
function swipeOwners(from: Element, root: Element): "refused" | HTMLElement[] {
  const rows: HTMLElement[] = []
  for (let el: Element | null = from; el && el !== root; el = el.parentElement) {
    if (el.matches('input, textarea, select, [contenteditable="true"], .cm-editor, canvas, video, [role="slider"], [data-own-swipe]'))
      return "refused"
    if (el.scrollWidth > el.clientWidth + 4 && /auto|scroll/.test(getComputedStyle(el).overflowX)) rows.push(el as HTMLElement)
  }
  return rows
}

/** On a phone, a sideways swipe on a page with tabs goes to the tab beside it: Books after Movies & shows,
 * Transactions after Overview. A thing's page doesn't turn, and the screen's edges are left to the phone's own back
 * gesture. */
function useDoorSwipe() {
  const navigate = useNavigate()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const { doors, active } = usePlace()
  const start = useRef<{ x: number; y: number; at: number; rows: { left: number; room: number }[] } | null>(null)
  const here = active && path === active.to ? doors.indexOf(active) : -1
  return {
    onTouchStart: (e: React.TouchEvent<HTMLElement>) => {
      const t = e.touches[0]
      const edge = t.clientX < 24 || t.clientX > window.innerWidth - 24
      const owners = here < 0 || e.touches.length !== 1 || edge ? "refused" : swipeOwners(e.target as Element, e.currentTarget)
      start.current =
        owners === "refused"
          ? null
          : {
              x: t.clientX,
              y: t.clientY,
              at: e.timeStamp,
              rows: owners.map((el) => ({ left: el.scrollLeft, room: el.scrollWidth - el.clientWidth })),
            }
    },
    onTouchEnd: (e: React.TouchEvent<HTMLElement>) => {
      const from = start.current
      start.current = null
      if (!from || window.getSelection()?.toString()) return
      const dx = e.changedTouches[0].clientX - from.x
      const dy = e.changedTouches[0].clientY - from.y
      if (e.timeStamp - from.at > 600 || Math.abs(dx) < 64 || Math.abs(dx) < Math.abs(dy) * 2) return
      if (from.rows.some((r) => (dx < 0 ? r.left < r.room - 2 : r.left > 2))) return
      const next = doors[here + (dx < 0 ? 1 : -1)]
      if (!next) return
      void navigate({ to: next.to as "/money", search: ((prev: Record<string, unknown>) => ({ ...prev, view: next.view })) as never })
      e.currentTarget.animate(
        [
          { opacity: 0.3, transform: `translateX(${dx < 0 ? 28 : -28}px)` },
          { opacity: 1, transform: "none" },
        ],
        { duration: 200, easing: "cubic-bezier(0.2, 0.8, 0.2, 1)" },
      )
    },
  }
}

const headButton =
  "relative flex size-9 items-center justify-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground"

/** A phone's top bar: the name of the page, which opens the list of every page, then search, reminders and the person. */
function MobileTop({ onSearch, onMap }: { onSearch: () => void; onMap: () => void }) {
  const name = usePageName()
  return (
    <header className="flex h-12 shrink-0 items-center border-b pr-2 pl-3 print:hidden">
      <button
        onClick={onMap}
        aria-label={`${name}: go to another page`}
        className="flex h-10 min-w-0 items-center gap-2 rounded-md pr-2 pl-1"
      >
        <Seal plain className="size-6 shrink-0" />
        <span className="truncate font-serif text-[20px] leading-none font-medium tracking-tight">{name}</span>
        <ChevronDown className="size-4 shrink-0 text-muted-foreground" />
      </button>
      <div className="ml-auto flex shrink-0 items-center">
        <UpdateButton className={cn(headButton, "[&>svg]:size-5")} side="bottom" align="end" />
        <button onClick={onSearch} aria-label="Search" className={headButton}>
          <Search className="size-5" />
        </button>
        <Reminders className={cn(headButton, "[&>svg]:size-5")} side="bottom" align="end" />
        <YouMenu className="ml-1 size-7.5" full />
      </div>
    </header>
  )
}

function MobileBar() {
  const places = usePlaces()
  const { place } = usePlace()
  const tab = "flex flex-col items-center gap-0.5 pt-2 text-[11px] font-medium"
  const link = (id: PlaceId) => {
    const p = places.find((x) => x.id === id)!
    return (
      <Link
        to={p.to as "/money"}
        search={{} as never}
        className={cn(tab, place === id ? "text-foreground" : "text-muted-foreground")}
        aria-current={place === id ? "page" : undefined}
      >
        <span className="relative">
          <p.icon className="size-5.5" strokeWidth={place === id ? 2 : 1.6} />
        </span>
        {p.label}
      </Link>
    )
  }
  return (
    <nav
      aria-label="Places"
      className="grid shrink-0 grid-cols-4 border-t bg-background/95 pb-[max(0.375rem,env(safe-area-inset-bottom))] backdrop-blur print:hidden"
    >
      {link("calendar")}
      {link("notes")}
      {link("media")}
      {link("money")}
    </nav>
  )
}

/** Notes: the tree of notes and folders beside the one that's open, like Settings beside its page. On a phone the
 * tree is the Notes page and a note opens over it. */
export function NotesLayout() {
  const mobile = useIsMobile()
  if (mobile) return <Outlet />
  return (
    <div className="flex h-full">
      <aside className="w-64 shrink-0 overflow-y-auto border-r">
        <NoteTree panel />
      </aside>
      <div className="h-full min-w-0 flex-1">
        <Outlet />
      </div>
    </div>
  )
}

export function NotesHome() {
  const mobile = useIsMobile()
  const newNote = useNewNote()
  const tree = useTree()
  if (mobile)
    return (
      <div className="h-full overflow-y-auto">
        <NoteTree panel />
      </div>
    )
  if (tree.isSuccess && (tree.data?.length ?? 0) === 0)
    return (
      <div className="mx-auto max-w-2xl px-8 pt-16">
        <Teach
          icon={NotebookPen}
          title="No notes yet"
          actions={
            <Button size="sm" variant="outline" onClick={() => newNote()}>
              <Plus className="size-3.5" /> New note
            </Button>
          }
        >
          Plans, lists, meeting notes, journal pages.
        </Teach>
      </div>
    )
  return <RecentNotes onNew={() => void newNote()} />
}

// The notes landing on a wide screen: the latest notes to pick up where you left off.
function RecentNotes({ onNew }: { onNew: () => void }) {
  const { data: notes = [] } = useQuery({
    queryKey: ["notes", "recent"],
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "note", limit: 200 } } }))) ?? [],
  })
  const recent = [...notes].sort((a, b) => b.updated_at.localeCompare(a.updated_at)).slice(0, 12)
  return (
    <Page>
      <PageHeader
        title="Recently edited"
        level={2}
        actions={
          <Button size="sm" onClick={onNew}>
            <Plus className="size-3.5" /> New note
          </Button>
        }
      />
      <div className="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-4">
        {recent.map((n) => (
          <Link
            key={n.id}
            to="/notes/$noteId"
            params={{ noteId: n.id }}
            className="flex min-h-28 flex-col rounded-xl border bg-card p-4 hover:bg-accent/40"
          >
            <span className="line-clamp-2 font-medium">{n.title || "Untitled"}</span>
            {n.snippet && <span className="mt-1 line-clamp-3 text-xs text-muted-foreground">{n.snippet}</span>}
            <span className="mt-auto pt-3 text-xs text-muted-foreground">
              {formatDistanceToNow(new Date(n.updated_at), { addSuffix: true })}
            </span>
          </Link>
        ))}
      </div>
      <p className="mt-8 text-xs text-muted-foreground">
        <kbd className="rounded-[3px] border px-1">Alt N</kbd> new note · <kbd className="rounded-[3px] border px-1">Ctrl K</kbd> search
      </p>
    </Page>
  )
}
