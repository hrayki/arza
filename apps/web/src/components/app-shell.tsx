import { useQuery } from "@tanstack/react-query"
import { Link, useLocation, useNavigate } from "@tanstack/react-router"
import { Menu, PanelLeftClose, PanelLeftOpen, Search, X } from "lucide-react"
import { useEffect, useState, type ReactNode } from "react"
import { api, unwrap, unwrapList } from "@/api/client"
import { PLACES, placeNameForPath, type PlaceGroup } from "@/components/places"
import { Seal } from "@/components/seal"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useLiveUpdates } from "@/lib/live"
import { cn } from "@/lib/utils"

const GROUPS: { key: PlaceGroup; label?: string }[] = [
  { key: "top" },
  { key: "workshop", label: "Workshop" },
  { key: "library", label: "Library" },
  { key: "ledgers", label: "Ledgers" },
  { key: "bottom" },
]

export function AppShell({ children }: { children: ReactNode }) {
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const [collapsed, setCollapsed] = useState(false)
  const [sheetOpen, setSheetOpen] = useState(false)
  const [searchOpen, setSearchOpen] = useState(false)
  const [query, setQuery] = useState("")

  useLiveUpdates(true)

  const settingsQuery = useQuery({
    queryKey: ["settings"],
    queryFn: () => unwrap(api.GET("/api/v1/settings")),
  })

  const hiddenLedgers = ((settingsQuery.data?.hidden_ledgers as string[] | undefined) ?? []).map((s) => s.toLowerCase())

  const visiblePlaces = PLACES.filter((p) => !p.ledgerKey || !hiddenLedgers.includes(p.ledgerKey))

  const searchQuery = useQuery({
    queryKey: ["search", query],
    enabled: searchOpen && query.trim().length > 0,
    queryFn: () => unwrapList(api.GET("/api/v1/search", { params: { query: { q: query.trim(), limit: 20 } } })),
  })

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault()
        setSearchOpen((v) => !v)
      }
      if (e.key === "Escape") setSearchOpen(false)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  const isCompact = collapsed || pathname === "/settings"
  const currentTitle = placeNameForPath(pathname)

  const goToEntity = (type: string, id: string) => {
    setSearchOpen(false)
    setQuery("")
    switch (type) {
      case "note":
      case "folder":
        void navigate({ to: "/notes", search: { id } as never })
        break
      case "file":
      case "file_folder":
        void navigate({ to: "/files" })
        break
      case "event":
      case "task":
        void navigate({ to: "/schedule" })
        break
      case "book":
        void navigate({ to: "/books" })
        break
      case "movie":
      case "show":
      case "episode":
        void navigate({ to: "/movies" })
        break
      case "game":
        void navigate({ to: "/games" })
        break
      case "podcast":
        void navigate({ to: "/podcasts" })
        break
      case "article":
        void navigate({ to: "/articles" })
        break
      case "track":
      case "album":
      case "artist":
      case "playlist":
        void navigate({ to: "/music" })
        break
      case "money_account":
      case "transaction":
      case "budget":
        void navigate({ to: "/money" })
        break
      case "food":
      case "meal":
      case "recipe":
        void navigate({ to: "/food" })
        break
      default:
        void navigate({ to: "/training" })
    }
  }

  return (
    <div className="flex h-dvh w-full overflow-hidden bg-background text-foreground">
      <aside className={cn("hidden h-full shrink-0 flex-col border-r bg-sidebar transition-all md:flex", isCompact ? "w-14" : "w-56")}>
        <div className="flex h-12 items-center justify-between px-3">
          <Link to="/" className="flex items-center gap-2 font-serif text-[20px] font-medium">
            <Seal className="size-6 shrink-0" />
            {!isCompact && <span>Arza</span>}
          </Link>
          <button
            type="button"
            onClick={() => setCollapsed((v) => !v)}
            className="rounded-md p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
            aria-label={isCompact ? "Expand sidebar" : "Collapse sidebar"}
          >
            {isCompact ? <PanelLeftOpen className="size-4" /> : <PanelLeftClose className="size-4" />}
          </button>
        </div>

        <div className="px-2 pb-2">
          <button
            type="button"
            onClick={() => setSearchOpen(true)}
            className={cn(
              "flex w-full items-center gap-2 rounded-md border bg-card px-2.5 py-1.5 text-xs text-muted-foreground hover:text-foreground",
              isCompact && "justify-center px-0",
            )}
          >
            <Search className="size-3.5 shrink-0" />
            {!isCompact && (
              <>
                <span className="flex-1 text-left">Search</span>
                <kbd className="rounded-md border px-1 text-[10px]">Ctrl K</kbd>
              </>
            )}
          </button>
        </div>

        <nav className="flex-1 overflow-y-auto px-2 py-1">
          {GROUPS.map((g) => {
            const items = visiblePlaces.filter((p) => p.group === g.key)
            if (items.length === 0) return null
            return (
              <div key={g.key} className={cn("mb-3", g.key === "bottom" && "mt-4 border-t pt-3")}>
                {g.label && !isCompact && (
                  <div className="px-2 pb-1 text-[11px] font-medium tracking-wide text-muted-foreground uppercase">{g.label}</div>
                )}
                {items.map((p) => {
                  const Icon = p.icon
                  const active = p.to === "/" ? pathname === "/" : pathname.startsWith(p.to)
                  return (
                    <Link
                      key={p.id}
                      to={p.to as "/"}
                      title={p.label}
                      className={cn(
                        "flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm transition-colors",
                        active ? "bg-accent font-medium text-foreground" : "text-sidebar-foreground hover:bg-accent/60",
                        isCompact && "justify-center px-0",
                      )}
                    >
                      <Icon className={cn("size-4 shrink-0", p.tone)} />
                      {!isCompact && <span className="truncate">{p.label}</span>}
                    </Link>
                  )
                })}
              </div>
            )
          })}
        </nav>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-12 shrink-0 items-center justify-between border-b bg-background px-4 md:hidden">
          <button type="button" onClick={() => setSheetOpen(true)} className="flex items-center gap-2 font-serif text-[20px] font-medium">
            <Seal className="size-5" />
            <span>{currentTitle}</span>
          </button>
          <div className="flex items-center gap-1">
            <Button variant="ghost" size="icon-sm" onClick={() => setSearchOpen(true)} aria-label="Search">
              <Search className="size-4" />
            </Button>
            <Button variant="ghost" size="icon-sm" onClick={() => setSheetOpen(true)} aria-label="Menu">
              <Menu className="size-4" />
            </Button>
          </div>
        </header>

        <main className="min-h-0 flex-1 overflow-hidden">{children}</main>

        <nav className="fixed inset-x-0 bottom-0 z-30 flex h-14 items-center justify-around border-t bg-card px-2 md:hidden">
          {visiblePlaces
            .filter((p) => ["activity", "schedule", "notes", "books", "settings"].includes(p.id))
            .slice(0, 5)
            .map((p) => {
              const Icon = p.icon
              const active = p.to === "/" ? pathname === "/" : pathname.startsWith(p.to)
              return (
                <Link
                  key={p.id}
                  to={p.to as "/"}
                  className={cn(
                    "flex flex-col items-center gap-0.5 text-[11px]",
                    active ? "font-medium text-foreground" : "text-muted-foreground",
                  )}
                >
                  <Icon className={cn("size-4", active ? p.tone : "text-muted-foreground")} />
                  <span>{p.label.split(" ")[0]}</span>
                </Link>
              )
            })}
        </nav>
      </div>

      {sheetOpen && (
        <div className="fixed inset-0 z-50 flex flex-col bg-background/95 p-4 backdrop-blur-xs md:hidden">
          <div className="mb-4 flex items-center justify-between border-b pb-3">
            <span className="font-serif text-[20px] font-medium">Pages</span>
            <Button variant="ghost" size="icon-sm" onClick={() => setSheetOpen(false)}>
              <X className="size-4" />
            </Button>
          </div>
          <div className="flex-1 space-y-1 overflow-y-auto">
            {visiblePlaces.map((p) => {
              const Icon = p.icon
              return (
                <Link
                  key={p.id}
                  to={p.to as "/"}
                  onClick={() => setSheetOpen(false)}
                  className="flex items-center gap-3 rounded-md px-3 py-2.5 text-[15px] hover:bg-accent"
                >
                  <Icon className={cn("size-4", p.tone)} />
                  <span>{p.label}</span>
                </Link>
              )
            })}
          </div>
        </div>
      )}

      {searchOpen && (
        <div
          className="fixed inset-0 z-50 flex items-start justify-center bg-foreground/20 p-4 pt-20 backdrop-blur-xs"
          onClick={() => setSearchOpen(false)}
        >
          <div className="w-full max-w-lg rounded-2xl border bg-card p-3 shadow-lg" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center gap-2 border-b pb-2">
              <Search className="size-4 text-muted-foreground" />
              <Input
                autoFocus
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Search notes, files, books, games, tasks..."
                className="border-0 shadow-none focus-visible:ring-0"
              />
              <Button variant="ghost" size="icon-xs" onClick={() => setSearchOpen(false)}>
                <X className="size-4" />
              </Button>
            </div>
            <div className="mt-2 max-h-80 overflow-y-auto">
              {query.trim() === "" ? (
                <div className="space-y-1 py-1">
                  {visiblePlaces.map((p) => {
                    const Icon = p.icon
                    return (
                      <button
                        key={p.id}
                        type="button"
                        onClick={() => {
                          setSearchOpen(false)
                          void navigate({ to: p.to as "/" })
                        }}
                        className="flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-sm hover:bg-accent"
                      >
                        <Icon className={cn("size-4", p.tone)} />
                        <span>{p.label}</span>
                      </button>
                    )
                  })}
                </div>
              ) : (searchQuery.data?.length ?? 0) === 0 ? (
                <p className="py-8 text-center text-sm text-muted-foreground">No matches</p>
              ) : (
                searchQuery.data?.map((hit) => (
                  <button
                    key={hit.id}
                    type="button"
                    onClick={() => goToEntity(hit.type, hit.id)}
                    className="flex w-full flex-col rounded-md px-2.5 py-2 text-left hover:bg-accent"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate text-sm font-medium">{hit.title || "Untitled"}</span>
                      <span className="rounded-full bg-secondary px-2 py-0.5 text-[11px] text-muted-foreground">{hit.type}</span>
                    </div>
                    {hit.snippet && <span className="truncate text-xs text-muted-foreground">{hit.snippet}</span>}
                  </button>
                ))
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
