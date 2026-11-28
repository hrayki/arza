import { Link, useNavigate, useRouterState } from "@tanstack/react-router"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { LogOut, PanelLeft, PanelLeftClose, Search, Settings, Trash2, type LucideIcon } from "lucide-react"
import { useSyncExternalStore, type ReactNode } from "react"
import { api, unwrap } from "@/api/client"
import { usePlace, usePlaces } from "@/components/places"
import { Seal } from "@/components/seal"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { meQuery } from "@/api/hooks"
import { NotificationBell } from "@/components/notification-bell"
import { Elapsed } from "@/features/training/training-page"
import { forgetCache } from "@/lib/persist"
import { setTheme, themeChoices, useTheme, type ThemePreference } from "@/lib/theme"
import { useMedia } from "@/lib/use-mobile"
import { cn } from "@/lib/utils"

const railKey = "arza.rail"
const listeners = new Set<() => void>()
let folded = readFolded()

function readFolded() {
  try {
    return localStorage.getItem(railKey) === "folded"
  } catch {
    return false
  }
}

function foldRail(next: boolean) {
  folded = next
  try {
    localStorage.setItem(railKey, next ? "folded" : "open")
  } catch {
    /* storage unavailable */
  }
  listeners.forEach((f) => f())
}

export const toggleRail = () => foldRail(!folded)

function useFolded() {
  return useSyncExternalStore(
    (f) => {
      listeners.add(f)
      return () => listeners.delete(f)
    },
    () => folded,
  )
}

const row = "flex items-center rounded-md text-muted-foreground hover:bg-accent/60 hover:text-foreground"
const rowOn = "bg-accent text-foreground"

/** The look of a list of pages beside a page, for the lists that aren't this one (the sections of Settings). */
export const listRow = cn(row, "h-7 w-full gap-2.5 px-2 text-left text-[14px]")
export const listRowOn = cn(rowOn, "font-medium")
export const listHeading =
  "small-caps flex h-7 items-center px-2 font-serif text-[15px] font-medium tracking-[0.12em] text-muted-foreground"

/**
 * The list beside every page on a wide screen: Arza's places, each with its pages beneath, so anything is one click
 * from anywhere. Folded, it's the places' icons.
 */
export function Rail({ onSearch }: { onSearch: () => void }) {
  const places = usePlaces()
  const { place, active } = usePlace()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const settings = path === "/settings" || path.startsWith("/settings/")
  const narrow = !useMedia("(min-width: 1024px)")
  const isFolded = useFolded() || settings || narrow

  if (isFolded) {
    return (
      <aside className="flex w-14 shrink-0 flex-col items-center border-r py-3 print:hidden" aria-label="Arza">
        {settings || narrow ? (
          <Link to="/today" title="Arza" aria-label="Arza" className="flex size-9 items-center justify-center">
            <Seal plain className="size-6.5" />
          </Link>
        ) : (
          <button
            onClick={() => foldRail(false)}
            title="Show the list (Ctrl \)"
            aria-label="Show the list"
            className={cn(row, "size-9 justify-center")}
          >
            <PanelLeft className="size-4.5" />
          </button>
        )}
        <button onClick={onSearch} title="Search (Ctrl K)" aria-label="Search" className={cn(row, "mt-1 size-9 justify-center")}>
          <Search className="size-4.5" />
        </button>
        <nav className="mt-3 flex min-h-0 flex-1 flex-col items-center gap-1 overflow-y-auto" aria-label="Places">
          {places.map((p) =>
            p.doors.length === 0 ? (
              <Link
                key={p.id}
                to={p.to as "/money"}
                search={{} as never}
                title={p.label}
                aria-label={p.label}
                aria-current={place === p.id ? "page" : undefined}
                className={cn(row, "relative size-9 justify-center", place === p.id && rowOn)}
              >
                <p.icon className="size-4.5" strokeWidth={1.7} style={{ color: p.color }} />
              </Link>
            ) : (
              <DropdownMenu key={p.id}>
                <DropdownMenuTrigger
                  title={p.label}
                  aria-label={p.label}
                  className={cn(row, "size-9 justify-center", place === p.id && rowOn)}
                >
                  <p.icon className="size-4.5" strokeWidth={1.7} style={{ color: p.color }} />
                </DropdownMenuTrigger>
                <DropdownMenuContent side="right" align="start" className="w-48">
                  <DropdownMenuLabel className="small-caps font-serif text-[15px] tracking-[0.12em] text-muted-foreground">
                    {p.label}
                  </DropdownMenuLabel>
                  {p.doors.map((d) => (
                    <DropdownMenuItem key={d.to} asChild>
                      <Link to={d.to as "/money"}>
                        <d.icon style={{ color: d.color }} /> {d.label}
                      </Link>
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
            ),
          )}
        </nav>
        <NotificationBell className={cn(row, "relative size-9 justify-center")} iconClassName="size-4.5" />
        <YouMenu className="mt-2" full />
      </aside>
    )
  }

  return (
    <aside className="flex w-60 shrink-0 flex-col border-r print:hidden" aria-label="Arza">
      <div className="flex h-14 shrink-0 items-center pr-2.5 pl-5">
        <Link to="/today" className="flex items-center gap-2 font-serif text-[20px] leading-none font-medium tracking-tight">
          <Seal plain className="size-6.5" />
          Arza
        </Link>
        <button
          onClick={() => foldRail(true)}
          title="Fold the list (Ctrl \)"
          aria-label="Fold the list"
          className={cn(row, "ml-auto size-8 justify-center")}
        >
          <PanelLeftClose className="size-4" />
        </button>
      </div>
      <div className="px-3">
        <button
          onClick={onSearch}
          className="flex h-8 w-full items-center gap-2 rounded-md border border-input bg-card px-2.5 text-[13px] text-muted-foreground hover:text-foreground"
        >
          <Search className="size-3.5" />
          Search
          <kbd className="ml-auto font-sans text-[11px] text-faint">Ctrl K</kbd>
        </button>
      </div>
      <nav className="mt-3 min-h-0 flex-1 overflow-y-auto px-3 pb-4" aria-label="Places">
        {places
          .filter((p) => p.doors.length === 0)
          .map((p) => (
            <Row key={p.id} to={p.to} on={place === p.id}>
              <Mark>
                <p.icon className="size-4" strokeWidth={1.7} style={{ color: p.color }} />
              </Mark>
              {p.label}
            </Row>
          ))}
        {places
          .filter((p) => p.doors.length > 0)
          .map((p) => (
            <div key={p.id} className="group/place mt-3.5">
              <div className="flex items-center pr-1">
                <h2 className={listHeading}>{p.label}</h2>
              </div>
              {p.doors.map((d) => (
                <Row key={d.to} to={d.to} on={place === p.id && active?.to === d.to}>
                  <Mark>
                    <d.icon className="size-4" strokeWidth={1.7} style={{ color: d.color }} />
                  </Mark>
                  {d.label}
                  {d.to === "/health" && <Workout />}
                </Row>
              ))}
            </div>
          ))}
      </nav>
      <Foot />
    </aside>
  )
}

export function Mark({ children }: { children: ReactNode }) {
  return <span className="flex w-5 shrink-0 justify-center">{children}</span>
}

function Row({ to, on, title, children }: { to: string; on: boolean; title?: string; children: ReactNode }) {
  return (
    <Link
      to={to as "/money"}
      search={{} as never}
      title={title}
      aria-current={on ? "page" : undefined}
      className={cn(listRow, on && listRowOn)}
    >
      {children}
    </Link>
  )
}

function Workout() {
  const { data = [] } = useQuery({
    queryKey: ["entities", "workout", "rail"],
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "workout", limit: 20 } } }))) ?? [],
    refetchInterval: 60_000,
  })
  const active = data.find((w) => w.properties?.started_at && !w.properties?.ended_at)
  if (!active) return null
  return (
    <span className="ml-auto flex items-center gap-1 text-xs font-normal text-muted-foreground" title={`${active.title}, in progress`}>
      <span className="size-1.5 rounded-full bg-madder" />
      <Elapsed since={String(active.properties?.started_at)} />
    </span>
  )
}

function Foot() {
  const path = useRouterState({ select: (s) => s.location.pathname })
  const { data: account } = useQuery(meQuery)
  const at = (to: string) => path === to || path.startsWith(to + "/")
  const tool = (to: string, Icon: LucideIcon, label: string) => (
    <Link
      to={to as "/trash"}
      title={label}
      aria-label={label}
      aria-current={at(to) ? "page" : undefined}
      className={cn(row, "size-8 shrink-0 justify-center", at(to) && rowOn)}
    >
      <Icon className="size-4" strokeWidth={1.7} />
    </Link>
  )
  return (
    <div className="shrink-0 border-t px-3 pt-2 pb-2.5">
      <div className="flex items-center pl-1.5">
        <YouMenu />
        <span className="ml-2.5 min-w-0 flex-1 truncate text-[14px] font-medium">{account?.username}</span>
        {tool("/settings", Settings, "Settings")}
        {tool("/trash", Trash2, "Trash")}
        <NotificationBell className={cn(row, "relative size-8 shrink-0 justify-center")} iconClassName="size-4" />
      </div>
    </div>
  )
}

/** The person: the theme and signing out; where there's no list beside the page, the pages that live at its foot too. */
export function YouMenu({ className, full }: { className?: string; full?: boolean }) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { data: account } = useQuery(meQuery)
  const { preference } = useTheme()
  const signOut = async () => {
    await api.POST("/api/v1/auth/logout")
    await forgetCache()
    qc.clear()
    navigate({ to: "/login" })
  }
  const name = account?.username ?? ""
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        title="You"
        aria-label={full ? "You: settings, trash, sign out" : "You: theme, sign out"}
        className={cn(
          "flex size-8 shrink-0 items-center justify-center rounded-full bg-seal font-serif text-[15px] leading-none font-medium text-seal-gold",
          className,
        )}
      >
        {(name.trim()[0] ?? "A").toUpperCase()}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" side="top" className="w-56">
        {name && (
          <DropdownMenuLabel className="pb-2">
            <span className="block truncate font-serif text-[17px] leading-tight font-medium">{name}</span>
          </DropdownMenuLabel>
        )}
        {full && (
          <>
            <DropdownMenuItem onSelect={() => navigate({ to: "/settings" })}>
              <Settings /> Settings
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => navigate({ to: "/trash" })}>
              <Trash2 /> Trash
            </DropdownMenuItem>
            <DropdownMenuSeparator />
          </>
        )}
        <DropdownMenuRadioGroup value={preference} onValueChange={(v) => setTheme(v as ThemePreference)}>
          {themeChoices.map((c) => (
            <DropdownMenuRadioItem key={c.value} value={c.value}>
              {c.label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={signOut}>
          <LogOut /> Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** The same places and pages on a phone, as one sheet of names to tap. */
export function PlaceMap({ onGo }: { onGo: () => void }) {
  const places = usePlaces()
  const { place, active } = usePlace()
  const tile = "flex h-11 items-center gap-2.5 rounded-xl border bg-card px-3 text-[15px]"
  return (
    <div className="min-h-0 flex-1 overflow-y-auto px-4 pt-1 pb-[max(1.25rem,env(safe-area-inset-bottom))]">
      {places
        .filter((p) => p.doors.length > 0)
        .map((p) => (
          <section key={p.id} className="mb-5">
            <h2 className="small-caps mb-2 px-1 font-serif text-[15px] font-medium tracking-[0.1em] text-muted-foreground">{p.label}</h2>
            <div className="grid grid-cols-2 gap-2">
              {p.doors.map((d) => {
                const on = place === p.id && active?.to === d.to
                return (
                  <Link
                    key={d.to}
                    to={d.to as "/money"}
                    onClick={onGo}
                    aria-current={on ? "page" : undefined}
                    className={cn(tile, on && "border-foreground font-medium")}
                  >
                    <d.icon className="size-4 shrink-0" strokeWidth={1.7} style={{ color: d.color }} />
                    <span className="truncate">{d.label}</span>
                  </Link>
                )
              })}
            </div>
          </section>
        ))}
    </div>
  )
}
