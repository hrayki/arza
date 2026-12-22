import { Link, useParams } from "@tanstack/react-router"
import { Check, ChevronLeft, Copy, FolderInput, Heart, Images, Loader2, Play, Plus, Trash2, Upload } from "lucide-react"
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react"
import { toast } from "sonner"
import { useEntity } from "@/api/hooks"
import { askValue } from "@/components/confirm"
import { Page, PageHeader, Tag } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { pickedFromInput, thumbUrl } from "@/features/files/api"
import { useUpload } from "@/features/files/uploads"
import { clock } from "@/lib/clock"
import { usePicture } from "@/lib/picture"
import { fitting, Tiles } from "@/components/virtual"
import { useRemove } from "@/lib/remove"
import { useIsMobile } from "@/lib/use-mobile"
import { cn } from "@/lib/utils"
import type { PhotoItem } from "@/api/schema"
import {
  type PhotoView,
  useAlbums,
  useLoosePhotos,
  useNewAlbum,
  useOnThisDay,
  usePhotoDuplicates,
  usePhotos,
  usePhotosMeta,
  useTrashPhotos,
} from "./api"
import { MoveToAlbum } from "./move-menu"
import { PhotoViewer } from "./viewer"

type Tab = "all" | "favourites" | "albums" | "duplicates"

export function PhotosPage() {
  const [tab, setTab] = useState<Tab>("all")
  const meta = usePhotosMeta()
  const folder = meta.data?.root_id
  return (
    <Page>
      <PageHeader
        title="Photos"
        tabs={{
          value: tab,
          onChange: setTab,
          options: [
            ["all", "All"],
            ["favourites", "Favourites"],
            ["albums", "Albums"],
            ["duplicates", "Duplicates"],
          ],
        }}
        actions={folder && <UploadPhotos folder={folder} />}
      />
      <div>
        {tab === "all" && (
          <>
            <OnThisDay />
            <Timeline view={{}} empty={<Empty folder={folder} />} />
          </>
        )}
        {tab === "favourites" && (
          <Timeline
            view={{ favourite: true }}
            empty={
              <Teach icon={Heart} title="No favourites yet">
                Heart any photo in the viewer to keep it here.
              </Teach>
            }
          />
        )}
        {tab === "albums" && <Albums root={folder} />}
        {tab === "duplicates" && <Duplicates />}
      </div>
    </Page>
  )
}

export function PhotoAlbumPage() {
  const { id } = useParams({ from: "/app/photos/albums/$id" })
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
      <Timeline view={{ album_id: id }} empty={<p className="text-sm text-muted-foreground">Nothing in this album yet.</p>} />
    </Page>
  )
}

function Empty({ folder }: { folder?: string }) {
  return (
    <Teach icon={Images} title="No photos yet" actions={folder && <UploadPhotos folder={folder} quiet />}>
      Upload photos and videos. Arza sorts them by date. Pictures added in Files show here when they're in the Photos folder.
    </Teach>
  )
}

function Duplicates() {
  const { data: groups = [], isLoading } = usePhotoDuplicates(true)
  const remove = useRemove()
  const trash = useTrashPhotos()
  const [viewer, setViewer] = useState<{ group: number; index: number } | null>(null)
  const viewed = viewer && groups[viewer.group]?.photos

  if (isLoading) return <Loader2 className="size-5 animate-spin text-muted-foreground" />
  if (!groups.length)
    return (
      <Teach icon={Copy} title="No duplicates found">
        Exact copies and near-identical photos will show up here so you can keep the best one.
      </Teach>
    )

  return (
    <div className="space-y-6">
      {groups.map((g, gi) => (
        <section key={gi} className="rounded-xl border p-4">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Tag>{g.reason === "exact" ? "Exact copy" : "Similar"}</Tag>
              <span className="text-xs text-muted-foreground tabular-nums">{g.photos.length} photos</span>
            </div>
            <Button size="sm" variant="outline" disabled={trash.isPending} onClick={() => trash.mutate(g.photos.slice(1))}>
              <Trash2 className="size-3.5" /> Keep the best, delete {g.photos.length - 1}
            </Button>
          </div>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {g.photos.map((p, pi) => (
              <div key={p.id} className="min-w-0">
                <button
                  onClick={() => setViewer({ group: gi, index: pi })}
                  className="relative block aspect-square w-full overflow-hidden rounded-xl bg-muted"
                >
                  <Thumb photo={p} className="size-full object-cover" />
                  {pi === 0 && (
                    <span className="absolute top-2 left-2 rounded-md bg-foreground/85 px-1.5 py-0.5 text-[11px] font-medium text-background">
                      Best
                    </span>
                  )}
                  {p.favourite && <Heart className="absolute top-2 right-2 size-4 fill-current text-(--rubric) drop-shadow" />}
                </button>
                <div className="mt-1.5 flex items-center justify-between gap-1">
                  <div className="min-w-0">
                    <div className="truncate text-xs font-medium">{p.title}</div>
                    <div className="text-[11px] text-muted-foreground tabular-nums">
                      {p.width && p.height ? `${p.width}×${p.height}` : ""}
                    </div>
                  </div>
                  <button
                    aria-label={`Delete ${p.title}`}
                    title="Delete"
                    onClick={() => void remove({ ...p, type: "file" })}
                    className="rounded-md p-1.5 text-muted-foreground hover:bg-accent hover:text-destructive"
                  >
                    <Trash2 className="size-3.5" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        </section>
      ))}
      {viewer && viewed && (
        <PhotoViewer
          photos={viewed}
          index={viewer.index}
          onIndex={(index) => setViewer({ ...viewer, index })}
          onClose={() => setViewer(null)}
        />
      )}
    </div>
  )
}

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
    <Button size="sm" variant="outline" onClick={() => void ask(parent)}>
      <Plus /> New album
    </Button>
  )
}

function AlbumCover({ coverId, coverVersion }: { coverId?: string; coverVersion?: string }) {
  if (!coverId)
    return (
      <div className="flex aspect-square w-full items-center justify-center rounded-xl bg-muted">
        <Images className="size-8 text-muted-foreground" />
      </div>
    )
  return (
    <div className="aspect-square w-full overflow-hidden rounded-xl bg-muted">
      <img
        src={thumbUrl({ id: coverId, version: coverVersion })}
        alt=""
        loading="lazy"
        className="size-full object-cover transition-opacity group-hover:opacity-90"
      />
    </div>
  )
}

function AlbumGrid({ parent, root, onLoose }: { parent?: string; root?: string; onLoose?: () => void }) {
  const { data, isLoading } = useAlbums(parent)
  const { data: loosePage } = useLoosePhotos(!!onLoose)
  const ask = useAskNewAlbum()
  if (isLoading) return null
  const looseCount = loosePage?.total ?? 0
  const looseCover = loosePage?.photos[0]
  const tile = "flex aspect-square w-full flex-col items-center justify-center gap-2 rounded-xl border border-dashed text-muted-foreground"
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(160px,1fr))] gap-5">
      {onLoose && looseCount > 0 && (
        <button onClick={onLoose} className="group min-w-0 text-left">
          <AlbumCover coverId={looseCover?.id} coverVersion={looseCover?.version} />
          <div className="mt-2 truncate text-sm font-medium">No album</div>
          <div className="text-xs text-muted-foreground tabular-nums">
            {looseCount} {looseCount === 1 ? "item" : "items"}
          </div>
        </button>
      )}
      {(data?.albums ?? []).map((a) => (
        <Link key={a.id} to="/photos/albums/$id" params={{ id: a.id }} className="group min-w-0">
          <AlbumCover coverId={a.cover_id} coverVersion={a.cover_version} />
          <div className="mt-2 truncate text-sm font-medium">{a.title}</div>
          <div className="text-xs text-muted-foreground tabular-nums">
            {a.count} {a.count === 1 ? "item" : "items"}
          </div>
        </Link>
      ))}
      {onLoose && (
        <button onClick={() => ask(parent ?? root ?? data?.root_id)} className="group min-w-0 text-left">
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

function Years({
  years,
  year,
  onYear,
  chips,
}: {
  years: number[]
  year: number | null
  onYear: (y: number | null) => void
  chips?: boolean
}) {
  if (years.length < 2) return null
  if (chips)
    return (
      <nav aria-label="Years" className="mb-4 flex gap-1.5 overflow-x-auto md:hidden">
        {years.map((y, i) => (
          <button
            key={y}
            onClick={() => onYear(i === 0 && year === null ? null : year === y ? null : y)}
            className={cn(
              "shrink-0 rounded-full border px-3 py-1 text-sm tabular-nums",
              (year ?? years[0]) === y ? "border-foreground bg-foreground text-background" : "text-muted-foreground",
            )}
          >
            {y}
          </button>
        ))}
      </nav>
    )
  return (
    <nav aria-label="Years" className="sticky top-4 flex shrink-0 flex-col items-end gap-0.5 self-start text-sm max-md:hidden">
      {years.map((y, i) => (
        <button
          key={y}
          onClick={() => onYear(i === 0 ? null : y)}
          className={cn(
            "rounded-md px-2 py-0.5 tabular-nums hover:bg-accent",
            (year ?? years[0]) === y ? "font-semibold text-foreground" : "text-muted-foreground",
          )}
        >
          {y}
        </button>
      ))}
    </nav>
  )
}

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
          const cover = m.photos[0]
          return (
            <button key={m.year} onClick={() => setOpen({ year: m.year, index: 0 })} className="group relative w-44 shrink-0 text-left">
              {cover && <Thumb photo={cover} className="aspect-[4/5] w-full rounded-xl object-cover group-hover:opacity-90" />}
              <span className="absolute inset-x-0 bottom-0 rounded-b-xl bg-gradient-to-t from-black/70 to-transparent p-3 pt-8 text-white">
                <span className="block text-sm font-semibold">{m.years_ago === 1 ? "1 year ago" : `${m.years_ago} years ago`}</span>
                <span className="text-xs opacity-90">
                  {m.year} · {m.photos.length} {m.photos.length === 1 ? "photo" : "photos"}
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

function Timeline({ view: base, empty }: { view: PhotoView; empty: ReactNode }) {
  const [year, setYear] = useState<number | null>(null)
  const [selected, setSelected] = useState<Set<string> | null>(null)
  const meta = usePhotosMeta()
  const years = base.album_id || base.loose || base.favourite ? [] : (meta.data?.years ?? [])
  const view = useMemo(() => (year ? { ...base, year } : base), [base, year])
  const first = usePhotos(base)
  const none = first.isSuccess && !first.data?.pages.some((p) => p.photos.length)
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
        <div className={cn("mb-3 flex min-h-8 items-center justify-end gap-2", none && "hidden")}>
          {selected ? (
            <>
              <span className="mr-auto text-sm tabular-nums">
                {selected.size ? `${selected.size} selected` : "Tap photos to select them"}
              </span>
              <MoveToAlbum
                ids={[...selected]}
                current={base.loose ? null : base.album_id}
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
        <Years years={years} year={year} onYear={setYear} chips />
        {year && (
          <div className="mb-4 flex items-center gap-2 text-sm">
            <span className="font-medium">From {year}</span>
            <Button variant="ghost" size="sm" className="h-7" onClick={() => setYear(null)}>
              Back to newest
            </Button>
          </div>
        )}
        <Days key={String(year ?? "")} view={view} empty={empty} selected={selected} onToggle={toggle} />
      </div>
      <Years years={years} year={year} onYear={setYear} />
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
  empty: ReactNode
  selected: Set<string> | null
  onToggle: (id: string) => void
}) {
  const q = usePhotos(view)
  const photos = useMemo(() => q.data?.pages.flatMap((p) => p.photos) ?? [], [q.data])
  const days = useMemo(() => {
    const out: { key: string; heading: ReactNode; count: number }[] = []
    let last: string | undefined
    photos.forEach((p, i) => {
      const label = dayLabel(new Date(p.taken_at))
      if (label === last) {
        out[out.length - 1].count++
        return
      }
      out.push({ key: p.id, heading: <h2 className={cn("pb-1 text-sm font-medium", i > 0 && "pt-5")}>{label}</h2>, count: 1 })
      last = label
    })
    return out
  }, [photos])
  const [open, setOpen] = useState<number | null>(null)
  const mobile = useIsMobile()
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = q
  const onRange = useCallback(
    (_: number, to: number) => {
      if (to >= photos.length - near && hasNextPage && !isFetchingNextPage) void fetchNextPage()
    },
    [photos.length, hasNextPage, isFetchingNextPage, fetchNextPage],
  )
  useEffect(() => {
    if (open !== null) onRange(open, open)
  }, [open, onRange])
  if (q.isLoading) return <Loader2 className="size-5 animate-spin text-muted-foreground" />
  if (!photos.length) return <>{empty}</>
  return (
    <div>
      <Tiles
        sections={days}
        across={mobile ? () => 3 : fitting(110, 4)}
        gap={4}
        height={(width) => width}
        headingHeight={48}
        keyOf={(i) => photos[i].id}
        onRange={onRange}
      >
        {(i) => (
          <Tile
            photo={photos[i]}
            selected={selected ? selected.has(photos[i].id) : undefined}
            onClick={() => (selected ? onToggle(photos[i].id) : setOpen(i))}
          />
        )}
      </Tiles>
      {isFetchingNextPage && <Loader2 className="size-5 animate-spin text-muted-foreground" />}
      {open !== null && <PhotoViewer photos={photos} index={open} onIndex={setOpen} onClose={() => setOpen(null)} />}
    </div>
  )
}

const near = 60

function Tile({ photo: p, selected, onClick }: { photo: PhotoItem; selected?: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      aria-label={p.title}
      aria-pressed={selected}
      className="relative block aspect-square w-full overflow-hidden rounded-[3px] bg-muted"
    >
      <Thumb
        photo={p}
        className={cn("size-full object-cover transition-transform hover:opacity-90", selected && "scale-90 rounded-[3px] opacity-80")}
      />
      {selected !== undefined && (
        <span
          className={cn(
            "absolute top-1.5 left-1.5 flex size-5 items-center justify-center rounded-full border-2 border-white shadow",
            selected ? "bg-primary text-primary-foreground" : "bg-black/20",
          )}
        >
          {selected && <Check className="size-3" strokeWidth={3} />}
        </span>
      )}
      {p.favourite && selected === undefined && (
        <Heart className="absolute top-1.5 right-1.5 size-3.5 fill-current text-(--rubric) drop-shadow" />
      )}
      {p.kind === "video" && (
        <span className="absolute right-1 bottom-1 flex items-center gap-0.5 rounded-[3px] bg-black/60 px-1 text-[11px] text-white">
          <Play className="size-2.5 fill-current" />
          {p.duration ? clock(p.duration) : ""}
        </span>
      )}
    </button>
  )
}

function Thumb({ photo, className }: { photo: PhotoItem; className: string }) {
  const picture = usePicture(photo.thumb ? thumbUrl(photo) : undefined)
  if (picture.src) return <img {...picture} alt="" loading="lazy" className={className} />
  return (
    <span className={cn("flex items-center justify-center bg-muted text-muted-foreground", className)}>
      <Images className="size-6 opacity-50" />
    </span>
  )
}

function UploadPhotos({ folder, quiet }: { folder: string; quiet?: boolean }) {
  const upload = useUpload(folder)
  const input = useRef<HTMLInputElement>(null)
  return (
    <>
      <input
        ref={input}
        type="file"
        accept="image/*,video/*,.heic,.heif"
        multiple
        hidden
        onChange={(e) => {
          upload(
            pickedFromInput(
              [...(e.target.files ?? [])].filter(
                (f) => f.type.startsWith("image/") || f.type.startsWith("video/") || /\.(heic|heif)$/i.test(f.name),
              ),
            ),
          )
          e.target.value = ""
        }}
      />
      <Button size="sm" variant={quiet ? "outline" : "default"} onClick={() => input.current?.click()}>
        <Upload className="size-3.5" />
        Upload
      </Button>
    </>
  )
}
