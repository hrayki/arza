import { Link, Outlet, useNavigate, useRouterState } from "@tanstack/react-router"
import { useQuery } from "@tanstack/react-query"
import { ChevronDown, Plus, Search } from "lucide-react"
import { lazy, Suspense, useEffect, useEffectEvent, useRef, useState } from "react"
import { meQuery } from "@/api/hooks"
import { find, isFinding } from "@/components/finding"
import { useToTop } from "@/components/page"
import { headButton, PhoneSheet } from "@/components/phone-sheet"
import { Reminders } from "@/components/reminders"
import { UpdateButton } from "@/components/update-button"
import { places, usePageName, usePlace, type PlaceId } from "@/components/places"
import { PlaceMap, Rail, toggleRail, YouMenu } from "@/components/rail"
import { Seal } from "@/components/seal"
import { UnsavedBar } from "@/components/saving"
import { AddSheet } from "@/features/adding/add-sheet"
import { StartersProvider } from "@/features/adding/starters"
import { UploadBar } from "@/features/files/upload-bar"
import { stop } from "@/features/music/player"
import { Playing } from "@/features/music/playing"
import { useNewNote } from "@/features/notes/new-note"
import { usePageTitle } from "@/lib/document-title"
import { resumeEditing } from "@/lib/editing"
import { useLiveUpdates } from "@/lib/live-updates"
import { useDefaultTimeZone } from "@/lib/settings"
import { writesHere } from "@/lib/use-key"
import { useIsMobile, useTyping } from "@/lib/use-mobile"
import { cn } from "@/lib/utils"

const CommandPalette = lazy(() => import("@/components/command-palette").then((m) => ({ default: m.CommandPalette })))
const Shortcuts = lazy(() => import("@/components/shortcuts").then((m) => ({ default: m.Shortcuts })))

export function AppShell() {
  return (
    <StartersProvider>
      <Shell />
    </StartersProvider>
  )
}

const goWithin = 1500

function useKeys(onHelp: () => void) {
  const newNote = useNewNote()
  const navigate = useNavigate()
  const going = useRef(0)
  const press = useEffectEvent((e: KeyboardEvent) => {
    const ctrl = e.metaKey || e.ctrlKey
    const run = (then: () => void) => {
      e.preventDefault()
      then()
    }
    if (ctrl && e.key.toLowerCase() === "k") return run(() => find(isFinding() ? null : { words: "" }))
    if (ctrl && e.key === "\\") return run(toggleRail)
    if (e.altKey && !ctrl && e.code === "KeyN") return run(() => void newNote())
    if (ctrl || e.altKey || writesHere(e.target) || document.querySelector("[role=dialog], [role=menu]")) return
    if (e.key === "?") return run(onHelp)
    const to = places.find((p) => e.code === `Key${p.letter}`)?.to
    if (to && e.timeStamp - going.current < goWithin) {
      going.current = 0
      e.stopPropagation()
      return run(() => void navigate({ to }))
    }
    going.current = e.code === "KeyG" ? e.timeStamp : 0
  })
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => press(e)
    window.addEventListener("keydown", onKey, true)
    return () => window.removeEventListener("keydown", onKey, true)
  }, [])
}

function Shell() {
  const mobile = useIsMobile()
  const typing = useTyping()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const onThing = useRouterState({ select: (s) => s.matches.at(-1)?.staticData.thing === true })
  const [sheet, setSheet] = useState<"map" | "add" | null>(null)
  const [helping, setHelping] = useState(false)
  const name = usePageName()
  const { doors, active } = usePlace()
  usePageTitle(active && active !== doors[0] ? active.label : name)
  useLiveUpdates()
  useDefaultTimeZone()
  useKeys(() => setHelping(true))

  useEffect(() => setSheet(null), [path])
  useEffect(() => stop, [])

  const { data: me } = useQuery(meQuery)
  const username = me?.username
  useEffect(() => {
    if (username) resumeEditing()
  }, [username])

  const page = useRef<HTMLElement>(null)
  const swipe = useDoorSwipe()
  const search = () => find({ words: "" })
  const over = (
    <>
      <Suspense>
        <CommandPalette onHelp={() => setHelping(true)} />
      </Suspense>
      <Suspense>{helping && <Shortcuts onClose={() => setHelping(false)} />}</Suspense>
    </>
  )

  if (mobile) {
    return (
      <div className="flex h-full flex-col pt-[env(safe-area-inset-top)] print:block print:h-auto">
        {!onThing && <MobileTop onSearch={search} onAdd={() => setSheet("add")} onMap={() => setSheet("map")} />}
        <main className="relative min-h-0 flex-1" {...swipe}>
          <Outlet />
        </main>
        {!typing && <UnsavedBar />}
        {!typing && <UploadBar compact />}
        {!typing && <Playing compact />}
        {!typing && <MobileBar />}
        {sheet === "map" && (
          <PhoneSheet
            fit
            label="Go to"
            onClose={() => setSheet(null)}
            bar={(close) => (
              <div className="flex h-12 items-center px-5 pt-2">
                <span className="font-serif text-[20px] font-medium">Go to</span>
                <button onClick={close} aria-label="Close" className={cn(headButton, "ml-auto")}>
                  <ChevronDown className="size-5" />
                </button>
              </div>
            )}
          >
            <PlaceMap onGo={() => setSheet(null)} />
          </PhoneSheet>
        )}
        {sheet === "add" && <AddSheet onClose={() => setSheet(null)} onTask={() => find({ words: "", task: true })} />}
        {over}
      </div>
    )
  }

  return (
    <div className="flex h-full print:block print:h-auto">
      <button
        onClick={() => page.current?.focus()}
        className="absolute top-2 left-2 z-50 -translate-y-20 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground focus:translate-y-0 print:hidden"
      >
        Skip to the page
      </button>
      <Rail onSearch={search} />
      <div className="relative flex min-w-0 flex-1 flex-col print:block">
        <main ref={page} tabIndex={-1} className="min-h-0 flex-1 outline-none">
          <Outlet />
        </main>
        <UnsavedBar />
        <UploadBar />
        <Playing />
      </div>
      {over}
    </div>
  )
}

function swipeOwners(from: Element, root: Element): "refused" | HTMLElement[] {
  const rows: HTMLElement[] = []
  for (let el: Element | null = from; el && el !== root; el = el.parentElement) {
    if (el.matches('input, textarea, select, [contenteditable="true"], .cm-editor, canvas, video, [role="slider"], [data-own-swipe]'))
      return "refused"
    if (el.scrollWidth > el.clientWidth + 4 && /auto|scroll/.test(getComputedStyle(el).overflowX)) rows.push(el as HTMLElement)
  }
  return rows
}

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
      void navigate({ to: next.to })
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

function MobileTop({ onSearch, onAdd, onMap }: { onSearch: () => void; onAdd: () => void; onMap: () => void }) {
  const name = usePageName()
  return (
    <header className="flex h-12 shrink-0 items-center border-b pr-2 pl-3 print:hidden">
      <button
        onClick={onMap}
        aria-label={`${name}: go to another page`}
        className="flex h-11 min-w-0 items-center gap-2 rounded-md pr-2 pl-1"
      >
        <Seal plain className="size-6 shrink-0" />
        <span className="truncate font-serif text-[20px] leading-8 font-medium tracking-tight">{name}</span>
        <ChevronDown className="size-4 shrink-0 text-muted-foreground" />
      </button>
      <div className="ml-auto flex shrink-0 items-center">
        <UpdateButton className={cn(headButton, "[&>svg]:size-5")} side="bottom" align="end" />
        <button onClick={onAdd} aria-label="Add" className={cn(headButton, "text-foreground")}>
          <Plus className="size-5.5" />
        </button>
        <button onClick={onSearch} aria-label="Search" className={headButton}>
          <Search className="size-5" />
        </button>
        <Reminders className={headButton} side="bottom" align="end" />
        <YouMenu className="ml-1 size-7.5" full />
      </div>
    </header>
  )
}

function MobileBar() {
  const { place } = usePlace()
  const toTop = useToTop()
  const tab = "flex flex-col items-center gap-0.5 pt-2 text-[11px] font-medium"
  const link = (id: PlaceId) => {
    const p = places.find((x) => x.id === id)!
    return (
      <Link
        to={p.to}
        onClick={() => toTop(p.to)}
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
      className="grid shrink-0 grid-cols-5 border-t bg-background/95 pb-[max(0.375rem,env(safe-area-inset-bottom))] backdrop-blur print:hidden"
    >
      {link("home")}
      {link("notes")}
      {link("photos")}
      {link("media")}
      {link("music")}
    </nav>
  )
}
