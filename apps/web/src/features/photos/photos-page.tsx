import { useQueryClient } from "@tanstack/react-query"
import { Link, useParams } from "@tanstack/react-router"
import { Check, ChevronLeft, FolderInput, Images, Loader2, Play, Plus, Upload, X } from "lucide-react"
import { useEffect, useMemo, useRef, useState } from "react"
import { toast } from "sonner"
import { useEntity } from "@/api/hooks"
import { askValue } from "@/components/confirm"
import { Page, PageHeader } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { clock } from "@/features/music/player-bar"
import { uploadFile } from "@/lib/upload"
import { cn } from "@/lib/utils"
import { type Photo, type PhotoView, photosKey, thumbUrl, useAlbums, useNewAlbum, useOnThisDay, usePhotos, usePhotoYears } from "./api"
import { MoveToAlbum } from "./move-menu"
import { PhotoViewer } from "./viewer"

type Tab = "all" | "albums"

/** The person's photos and videos: everything inside the Photos folder, by day; its folders as albums. */
export function PhotosPage() {
  const [tab, setTab] = useState<Tab>("all")
  const albums = useAlbums()
  const folder = albums.data?.folder
  return (
    <Page>
      <PageHeader
        title="Photos"
        tabs={{
          value: tab,
          onChange: setTab,
          options: [
            ["all", "All"],
            ["albums", "Albums"],
          ],
        }}
        actions={folder && <UploadPhotos folder={folder} />}
      />
      <div>
        {tab === "all" && (
          <>
            <OnThisDay />
            <Timeline view={{}} empty={<Empty />} />
          </>
        )}
        {tab === "albums" && <Albums root={folder} />}
      </div>
    </Page>
  )
}

/** One album (a folder inside Photos): the albums inside it, then its photos. */
export function PhotoAlbumPage() {
  const { id } = useParams({ strict: false }) as { id: string }
  const entity = useEntity(id)
  const inner = useAlbums(id)
  return (
    <Page>
      <PageHeader
        title={
          <span className="flex items-center gap-2">
            <Link to="/photos" className="text-muted-foreground hover:text-foreground">
              Photos
            </Link>
            <span className="text-muted-foreground">/</span>
            {entity.data?.title ?? ""}
          </span>
        }
        actions={
          <div className="flex gap-2">
            <NewAlbumButton parent={id} />
            <UploadPhotos folder={id} />
          </div>
        }
      />
      {(inner.data?.albums?.length ?? 0) > 0 && (
        <div className="mb-6">
          <AlbumGrid parent={id} />
        </div>
      )}
      <Timeline view={{ album: id }} empty={<p className="text-sm text-muted-foreground">Nothing in this album yet.</p>} />
    </Page>
  )
}

function Empty() {
  return (
    <Teach icon={Images} title="No photos yet">
      Upload photos and videos. Arza sorts them by date and place.
    </Teach>
  )
}

/** The Albums tab: the albums in Photos, a new one, and the photos in none. */
function Albums({ root }: { root?: string }) {
  const [loose, setLoose] = useState(false)
  if (loose)
    return (
      <div>
        <button
          onClick={() => setLoose(false)}
          className="mb-4 flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
        >
          <ChevronLeft className="size-4" /> Albums
        </button>
        <h2 className="mb-4 text-lg font-semibold">No album</h2>
        <Timeline view={{ loose: true }} empty={<p className="text-sm text-muted-foreground">Every photo is in an album.</p>} />
      </div>
    )
  return <AlbumGrid parent={undefined} root={root} onLoose={() => setLoose(true)} />
}

function useAskNewAlbum() {
  const create = useNewAlbum()
  return async (parent?: string) => {
    if (!parent) return
    const title = (await askValue("New album", { label: "Name", action: "Create" }))?.trim()
    if (title) create.mutate({ title, parent }, { onSuccess: () => toast.success(`Made ${title}`) })
  }
}

function NewAlbumButton({ parent }: { parent: string }) {
  const ask = useAskNewAlbum()
  return (
    <Button variant="outline" onClick={() => ask(parent)}>
      <Plus /> New album
    </Button>
  )
}

/** An album's look: its newest pictures, up to four, the way Files shows a folder. */
function Collage({ ids }: { ids: string[] }) {
  const n = ids.length
  if (n === 0)
    return (
      <div className="flex aspect-square w-full items-center justify-center rounded-xl bg-muted">
        <Images className="size-8 text-muted-foreground" />
      </div>
    )
  return (
    <div
      className={cn(
        "grid aspect-square w-full gap-0.5 overflow-hidden rounded-xl bg-muted",
        n === 1 ? "grid-cols-1" : "grid-cols-2",
        n >= 3 && "grid-rows-2",
      )}
    >
      {ids.map((id, i) => (
        <img
          key={id}
          src={thumbUrl({ id })}
          alt=""
          loading="lazy"
          className={cn("size-full object-cover transition-opacity group-hover:opacity-90", n === 3 && i === 0 && "row-span-2")}
        />
      ))}
    </div>
  )
}

function AlbumGrid({ parent, root, onLoose }: { parent?: string; root?: string; onLoose?: () => void }) {
  const { data, isLoading } = useAlbums(parent)
  const looseYears = usePhotoYears({ loose: true })
  const loose = usePhotos({ loose: true })
  const ask = useAskNewAlbum()
  if (isLoading) return null
  const looseCount = onLoose ? (looseYears.data ?? []).reduce((n, y) => n + y.count, 0) : 0
  const tile = "flex aspect-square w-full flex-col items-center justify-center gap-2 rounded-xl border border-dashed text-muted-foreground"
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(160px,1fr))] gap-5">
      {onLoose && looseCount > 0 && (
        <button onClick={onLoose} className="group min-w-0 text-left">
          <Collage ids={(loose.data?.pages[0]?.items ?? []).slice(0, 4).map((p) => p.id)} />
          <div className="mt-2 truncate text-sm font-medium">No album</div>
          <div className="text-xs text-muted-foreground">
            {looseCount} {looseCount === 1 ? "item" : "items"}
          </div>
        </button>
      )}
      {(data?.albums ?? []).map((a) => (
        <Link key={a.id} to="/photos/albums/$id" params={{ id: a.id }} className="group min-w-0">
          <Collage ids={a.covers ?? []} />
          <div className="mt-2 truncate text-sm font-medium">{a.title}</div>
          <div className="text-xs text-muted-foreground">
            {a.count} {a.count === 1 ? "item" : "items"}
          </div>
        </Link>
      ))}
      {onLoose && (
        <button onClick={() => ask(parent ?? root ?? data?.folder)} className="group min-w-0 text-left">
          <div className={cn(tile, "group-hover:bg-accent/40 group-hover:text-foreground")}>
            <Plus className="size-8" />
          </div>
          <div className="mt-2 truncate text-sm font-medium">New album</div>
        </button>
      )}
    </div>
  )
}

const dayLabel = (d: Date) => {
  const today = new Date()
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1)
  if (d.toDateString() === today.toDateString()) return "Today"
  if (d.toDateString() === yesterday.toDateString()) return "Yesterday"
  return d.toLocaleDateString(undefined, {
    weekday: "short",
    day: "numeric",
    month: "long",
    year: d.getFullYear() === today.getFullYear() ? undefined : "numeric",
  })
}

// The years with photos, beside the timeline: picking one starts the timeline there.
function Years({
  view,
  year,
  onYear,
  chips,
}: {
  view: PhotoView
  year: number | null
  onYear: (y: number | null) => void
  chips?: boolean
}) {
  const { data: years = [] } = usePhotoYears(view)
  if (years.length < 2) return null
  if (chips)
    return (
      <nav aria-label="Years" className="mb-4 flex gap-1.5 overflow-x-auto md:hidden">
        {years.map((y, i) => (
          <button
            key={y.year}
            onClick={() => onYear(i === 0 ? null : y.year)}
            className={cn(
              "shrink-0 rounded-full border px-3 py-1 text-sm tabular-nums",
              (year ?? years[0].year) === y.year ? "border-foreground bg-foreground text-background" : "text-muted-foreground",
            )}
          >
            {y.year}
          </button>
        ))}
      </nav>
    )
  return (
    <nav aria-label="Years" className="sticky top-4 flex shrink-0 flex-col items-end gap-0.5 self-start text-sm max-md:hidden">
      {years.map((y, i) => (
        <button
          key={y.year}
          onClick={() => onYear(i === 0 ? null : y.year)}
          title={`${y.count} ${y.count === 1 ? "photo" : "photos"}`}
          className={cn(
            "rounded-md px-2 py-0.5 tabular-nums hover:bg-accent",
            (year ?? years[0].year) === y.year ? "font-semibold text-foreground" : "text-muted-foreground",
          )}
        >
          {y.year}
        </button>
      ))}
    </nav>
  )
}

// Photos taken on today's date in earlier years, a card for each year.
function OnThisDay() {
  const { data: memories = [] } = useOnThisDay()
  const [open, setOpen] = useState<{ year: number; index: number } | null>(null)
  if (!memories.length) return null
  const shown = open ? (memories.find((m) => m.year === open.year)?.photos ?? []) : []
  return (
    <section className="mb-8">
      <h2 className="mb-2 text-sm font-semibold">On this day</h2>
      <div className="flex gap-3 overflow-x-auto pb-1">
        {memories.map((m) => {
          const cover = (m.photos ?? [])[0]
          return (
            <button key={m.year} onClick={() => setOpen({ year: m.year, index: 0 })} className="group relative w-44 shrink-0 text-left">
              {cover && (
                <img
                  src={thumbUrl(cover)}
                  alt=""
                  loading="lazy"
                  className="aspect-[4/5] w-full rounded-xl object-cover group-hover:opacity-90"
                />
              )}
              <span className="absolute inset-x-0 bottom-0 rounded-b-xl bg-gradient-to-t from-black/70 to-transparent p-3 pt-8 text-white">
                <span className="block text-sm font-semibold">{m.years_ago === 1 ? "1 year ago" : `${m.years_ago} years ago`}</span>
                <span className="text-xs opacity-90">
                  {m.year} · {(m.photos ?? []).length} {(m.photos ?? []).length === 1 ? "photo" : "photos"}
                </span>
              </span>
            </button>
          )
        })}
      </div>
      {open && shown.length > 0 && (
        <PhotoViewer photos={shown} index={open.index} onIndex={(i) => setOpen({ ...open, index: i })} onClose={() => setOpen(null)} />
      )}
    </section>
  )
}

function Timeline({ view: base, empty }: { view: PhotoView; empty: React.ReactNode }) {
  const [year, setYear] = useState<number | null>(null)
  const [selected, setSelected] = useState<Set<string> | null>(null)
  const view = useMemo(() => (year ? { ...base, to: new Date(year + 1, 0, 1).toISOString() } : base), [base, year])
  const toggle = (id: string) =>
    setSelected((s) => {
      const n = new Set(s)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  return (
    <div className="flex gap-4">
      <div className="min-w-0 flex-1">
        <div className="mb-3 flex min-h-8 items-center justify-end gap-2">
          {selected ? (
            <>
              <span className="mr-auto text-sm tabular-nums">
                {selected.size ? `${selected.size} selected` : "Tap photos to select them"}
              </span>
              <MoveToAlbum
                ids={[...selected]}
                current={base.loose ? null : base.album}
                onMoved={() => setSelected(null)}
                trigger={
                  <Button size="sm" variant="outline" disabled={!selected.size}>
                    <FolderInput className="size-3.5" /> Move to album
                  </Button>
                }
              />
              <Button size="sm" variant="ghost" onClick={() => setSelected(null)}>
                Done
              </Button>
            </>
          ) : (
            <Button size="sm" variant="ghost" className="text-muted-foreground" onClick={() => setSelected(new Set())}>
              Select
            </Button>
          )}
        </div>
        <Years view={base} year={year} onYear={setYear} chips />
        {year && (
          <div className="mb-4 flex items-center gap-2 text-sm">
            <span className="font-medium">From {year}</span>
            <Button variant="ghost" size="sm" className="h-7" onClick={() => setYear(null)}>
              Back to newest
            </Button>
          </div>
        )}
        <Days key={view.to ?? ""} view={view} empty={empty} selected={selected} onToggle={toggle} />
      </div>
      <Years view={base} year={year} onYear={setYear} />
    </div>
  )
}

function Days({
  view,
  empty,
  selected,
  onToggle,
}: {
  view: PhotoView
  empty: React.ReactNode
  selected: Set<string> | null
  onToggle: (id: string) => void
}) {
  const q = usePhotos(view)
  const photos = useMemo(() => q.data?.pages.flatMap((p) => p.items ?? []) ?? [], [q.data])
  const days = useMemo(() => {
    const out: { label: string; items: { p: Photo; i: number }[] }[] = []
    photos.forEach((p, i) => {
      const label = dayLabel(new Date(p.taken_at))
      if (out.at(-1)?.label !== label) out.push({ label, items: [] })
      out.at(-1)!.items.push({ p, i })
    })
    return out
  }, [photos])
  const [open, setOpen] = useState<number | null>(null)
  const end = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = end.current
    if (!el) return
    const io = new IntersectionObserver(
      (e) => {
        if (e[0].isIntersecting && q.hasNextPage && !q.isFetchingNextPage) void q.fetchNextPage()
      },
      { rootMargin: "800px" },
    )
    io.observe(el)
    return () => io.disconnect()
  }, [q])
  if (q.isLoading) return <Loader2 className="size-5 animate-spin text-muted-foreground" />
  if (!photos.length) return <>{empty}</>
  return (
    <div className="space-y-6">
      {days.map((d) => (
        <section key={d.label + d.items[0].i}>
          <h2 className="mb-2 text-sm font-medium">{d.label}</h2>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(110px,1fr))] gap-1 max-md:grid-cols-3">
            {d.items.map(({ p, i }) => (
              <button
                key={p.id}
                onClick={() => (selected ? onToggle(p.id) : setOpen(i))}
                className="relative aspect-square overflow-hidden rounded-[3px] bg-muted"
              >
                <img
                  src={thumbUrl(p)}
                  alt={p.title}
                  loading="lazy"
                  className={cn(
                    "size-full object-cover transition-all hover:opacity-90",
                    selected?.has(p.id) && "scale-90 rounded-[3px] opacity-80",
                  )}
                />
                {selected && (
                  <span
                    className={cn(
                      "absolute top-1.5 left-1.5 flex size-5 items-center justify-center rounded-full border-2 border-white shadow",
                      selected.has(p.id) ? "bg-primary text-primary-foreground" : "bg-black/20",
                    )}
                  >
                    {selected.has(p.id) && <Check className="size-3" strokeWidth={3} />}
                  </span>
                )}
                {p.kind === "video" && (
                  <span className="absolute right-1 bottom-1 flex items-center gap-0.5 rounded-[3px] bg-black/60 px-1 text-[11px] text-white">
                    <Play className="size-2.5 fill-current" />
                    {p.duration ? clock(p.duration) : ""}
                  </span>
                )}
              </button>
            ))}
          </div>
        </section>
      ))}
      <div ref={end} />
      {q.isFetchingNextPage && <Loader2 className="size-5 animate-spin text-muted-foreground" />}
      {open != null && <PhotoViewer photos={photos} index={open} onIndex={setOpen} onClose={() => setOpen(null)} />}
    </div>
  )
}

function UploadPhotos({ folder }: { folder: string }) {
  const qc = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null)
  const stop = useRef<AbortController | null>(null)
  const pick = async (files: FileList | null) => {
    const list = [...(files ?? [])].filter(
      (f) => f.type.startsWith("image/") || f.type.startsWith("video/") || /\.(heic|heif)$/i.test(f.name),
    )
    if (!list.length) return
    setProgress({ done: 0, total: list.length })
    const ctl = new AbortController()
    stop.current = ctl
    let failed = 0
    let done = 0
    for (const [i, f] of list.entries()) {
      if (ctl.signal.aborted) break
      try {
        await uploadFile(f, { folder, signal: ctl.signal })
        done++
      } catch {
        if (!ctl.signal.aborted) failed++
      }
      setProgress({ done: i + 1, total: list.length })
    }
    stop.current = null
    setProgress(null)
    if (ctl.signal.aborted) toast(done ? `Stopped. ${done} of ${list.length} uploaded` : "Upload cancelled")
    else if (failed) toast.error(`${failed} of ${list.length} didn't upload`)
    else toast.success(list.length === 1 ? "Uploaded" : `${list.length} uploaded`)
    // Photos show once read: look again in a moment.
    for (const ms of [0, 2000, 6000]) setTimeout(() => qc.invalidateQueries({ queryKey: photosKey }), ms)
  }
  return (
    <>
      <input
        ref={input}
        type="file"
        accept="image/*,video/*,.heic,.heif"
        multiple
        hidden
        onChange={(e) => {
          void pick(e.target.files)
          e.target.value = ""
        }}
      />
      <Button size="sm" disabled={!!progress} onClick={() => input.current?.click()}>
        {progress ? <Loader2 className="size-3.5 animate-spin" /> : <Upload className="size-3.5" />}
        {progress ? `Uploading ${Math.min(progress.done + 1, progress.total)} of ${progress.total}` : "Upload"}
      </Button>
      {progress && (
        <Button size="sm" variant="outline" onClick={() => stop.current?.abort()}>
          <X className="size-3.5" /> Cancel
        </Button>
      )}
    </>
  )
}
