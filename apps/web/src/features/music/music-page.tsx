import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { Disc3, ListMusic, Loader2, Play, Plus, Shuffle, Upload, Volume2, X } from "lucide-react"
import { useRef, useState, type ReactNode } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { Page, PageHeader, PageTools } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { listAll, mediaMeta } from "@/features/library/api"
import { uploadFile } from "@/lib/upload"
import { cn } from "@/lib/utils"
import { clock } from "./player-bar"
import { playList, usePlayer, type Track } from "./player"

export const musicKey = ["music"] as const

export type Album = { id: string; title: string; artist: string; artist_id?: string; year?: number; cover?: string; tracks: number }
type Artist = { id: string; name: string; tracks: number; albums: number }
type Playlist = { id: string; title: string; tracks: number }

type MusicLibrary = {
  tracks: Track[]
  albums: Album[]
  artists: Artist[]
  playlists: Playlist[]
  folder?: string
  related: Map<string, EntitySummary>
}

const str = (v: unknown) => (typeof v === "string" ? v : "")
const num = (v: unknown) => (typeof v === "number" ? v : 0)
const lower = (s: string | undefined) => (s ?? "").toLowerCase()

export const albumCover = (e?: { metadata?: unknown }) => (e ? str(mediaMeta(e, "thumb")) || undefined : undefined)

export const playlistOrder = async (id: string) =>
  ((await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))).relations ?? [])
    .filter((r) => r.type === "in_playlist" && r.source_id === id)
    .sort((a, b) => (a.position ?? 0) - (b.position ?? 0))
    .map((r) => r.target_id)

async function musicFiles(folders: EntitySummary[]) {
  const root = folders.find((f) => f.builtin === "music" || (f.metadata as Record<string, unknown> | undefined)?.builtin === "music")
  if (!root) return { folder: undefined, files: new Set<string>() }
  const under = new Set([root.id])
  for (let grew = true; grew;) {
    grew = false
    for (const f of folders)
      if (f.parent_id && under.has(f.parent_id) && !under.has(f.id)) {
        under.add(f.id)
        grew = true
      }
  }
  const lists = await Promise.all([...under].map((id) => listAll("file", { parent_id: id })))
  return { folder: root.id, files: new Set(lists.flat().map((f) => f.id)) }
}

export async function loadMusic(): Promise<MusicLibrary> {
  const [all, albumList, artistList, playlistList, folders] = await Promise.all(
    ["track", "album", "artist", "playlist", "file_folder"].map((t) => listAll(t)),
  )
  const { folder, files } = await musicFiles(folders)
  const related = new Map([...albumList, ...artistList].map((e) => [e.id, e]))
  const tracks: Track[] = all
    .filter((t) => files.has(str(t.properties.file)))
    .map((t) => {
      const p = t.properties
      const file = str(p.file)
      const artist = related.get(str(p.artist))
      const album = related.get(str(p.album))
      const tr: Track = { id: t.id, title: t.title, artist: "", file_id: file }
      if (num(p.track_number)) tr.track_number = num(p.track_number)
      if (num(p.disc_number)) tr.disc_number = num(p.disc_number)
      if (num(p.duration)) tr.duration = num(p.duration)
      if (artist) Object.assign(tr, { artist: artist.title, artist_id: artist.id })
      if (album) Object.assign(tr, { album: album.title, album_id: album.id, cover: albumCover(album) })
      if (!tr.cover && file && str((t.metadata as Record<string, unknown> | undefined)?.thumb)) tr.cover = `/api/v1/files/${file}/thumb`
      return tr
    })
    .sort(
      (a, b) =>
        lower(a.artist).localeCompare(lower(b.artist)) ||
        lower(a.album).localeCompare(lower(b.album)) ||
        (a.disc_number ?? 0) - (b.disc_number ?? 0) ||
        (a.track_number ?? 0) - (b.track_number ?? 0) ||
        lower(a.title).localeCompare(lower(b.title)),
    )
  const years = new Map<string, number>()
  for (const t of all)
    if (num(t.properties.year) && !years.has(str(t.properties.album))) years.set(str(t.properties.album), num(t.properties.year))
  const albums = new Map<string, Album>()
  const artists = new Map<string, Artist & { ids: Set<string> }>()
  for (const t of tracks) {
    if (t.album_id) {
      let a = albums.get(t.album_id)
      if (!a) {
        const e = related.get(t.album_id)
        a = { id: t.album_id, title: t.album ?? "", cover: t.cover, artist: t.artist, artist_id: t.artist_id, tracks: 0 }
        const by = e && related.get(str(e.properties.artist))
        if (by) Object.assign(a, { artist: by.title, artist_id: by.id })
        const year = num((e?.metadata as Record<string, unknown> | undefined)?.year) || years.get(t.album_id)
        if (year) a.year = year
        albums.set(t.album_id, a)
      }
      a.tracks++
    }
    if (t.artist_id) {
      let a = artists.get(t.artist_id)
      if (!a) {
        a = { id: t.artist_id, name: t.artist, tracks: 0, albums: 0, ids: new Set() }
        artists.set(t.artist_id, a)
      }
      a.tracks++
      if (t.album_id) a.ids.add(t.album_id)
    }
  }
  const sizes = await Promise.all(playlistList.map((pl) => playlistOrder(pl.id).then((ids) => ids.length)))
  return {
    tracks,
    albums: [...albums.values()].sort((a, b) => lower(a.artist).localeCompare(lower(b.artist)) || (a.year ?? 0) - (b.year ?? 0)),
    artists: [...artists.values()]
      .map(({ ids, ...a }) => ({ ...a, albums: ids.size }))
      .sort((a, b) => lower(a.name).localeCompare(lower(b.name))),
    playlists: playlistList.map((pl, i) => ({ id: pl.id, title: pl.title, tracks: sizes[i] })),
    folder,
    related,
  }
}

export const useMusic = () => useQuery({ queryKey: musicKey, queryFn: loadMusic })

export type MusicSearch = { tab?: "playlists" | "albums" | "artists" }

const tabs = [
  ["songs", "Songs"],
  ["playlists", "Playlists"],
  ["albums", "Albums"],
  ["artists", "Artists"],
] as const

/** The person's own music, to listen to: what they uploaded, by album, artist, song or playlist. */
export function MusicPage() {
  const { data, isLoading } = useMusic()
  const search = useSearch({ strict: false }) as MusicSearch
  const navigate = useNavigate()
  const tab = search.tab ?? "songs"
  const tracks = data?.tracks ?? []
  return (
    <Page>
      <PageHeader
        title="Music"
        tabs={
          tracks.length > 0
            ? { value: tab, options: tabs, onChange: (t) => navigate({ to: "/music", search: t === "songs" ? {} : { tab: t } }) }
            : undefined
        }
        actions={
          tracks.length > 0 && (
            <>
              <Button size="sm" variant="outline" className="h-8" onClick={() => playList(tracks, { shuffle: true })}>
                <Shuffle className="size-3.5" /> <span className="max-sm:hidden">Shuffle all</span>
              </Button>
              {data?.folder && <UploadMusic folder={data.folder} />}
            </>
          )
        }
      />
      {!isLoading && tracks.length === 0 ? (
        <Teach icon={Disc3} title="No music yet" actions={data?.folder && <UploadMusic folder={data.folder} />}>
          Upload your songs and Arza sorts them by artist and album. They count toward your storage.
        </Teach>
      ) : (
        <>
          <PageTools className="max-sm:hidden">
            <span className="text-sm text-muted-foreground tabular-nums">
              {data?.albums?.length ? `${data.albums.length} ${data.albums.length === 1 ? "album" : "albums"} · ` : ""}
              {tracks.length} {tracks.length === 1 ? "song" : "songs"}
            </span>
          </PageTools>
          {tab === "albums" && <Albums />}
          {tab === "artists" && <Artists />}
          {tab === "songs" && <TrackList tracks={tracks} covers />}
          {tab === "playlists" && <Playlists />}
        </>
      )}
    </Page>
  )
}

function UploadMusic({ folder }: { folder: string }) {
  const qc = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const stop = useRef<AbortController | null>(null)
  const [progress, setProgress] = useState<{ done: number; total: number; part: number } | null>(null)
  const pick = async (files: FileList | null) => {
    const list = [...(files ?? [])].filter((f) => f.type.startsWith("audio/") || /\.(mp3|m4a|aac|flac|ogg|opus|wav)$/i.test(f.name))
    if (!list.length) return
    const ctrl = new AbortController()
    stop.current = ctrl
    setProgress({ done: 0, total: list.length, part: 0 })
    let failed = 0
    let sent = 0
    for (const [i, f] of list.entries()) {
      if (ctrl.signal.aborted) break
      try {
        await uploadFile(f, { folder, signal: ctrl.signal, onProgress: (part) => setProgress({ done: i, total: list.length, part }) })
        sent++
      } catch {
        if (!ctrl.signal.aborted) failed++
      }
      setProgress({ done: i + 1, total: list.length, part: 0 })
    }
    stop.current = null
    setProgress(null)
    if (ctrl.signal.aborted) toast(sent ? `Stopped after ${sent} of ${list.length}` : "Upload cancelled")
    else if (failed) toast.error(`${failed} of ${list.length} didn't upload`)
    else toast.success(list.length === 1 ? "Uploaded: Arza is reading it" : `${list.length} songs uploaded: Arza is reading them`)
    // Songs become tracks once read: look again in a moment.
    if (sent) for (const ms of [1500, 5000, 12000]) setTimeout(() => qc.invalidateQueries({ queryKey: musicKey }), ms)
  }
  return (
    <>
      <input
        ref={input}
        type="file"
        accept="audio/*,.mp3,.m4a,.flac,.ogg,.opus"
        multiple
        hidden
        onChange={(e) => {
          void pick(e.target.files)
          e.target.value = ""
        }}
      />
      {progress && (
        <Button size="sm" variant="ghost" onClick={() => stop.current?.abort()}>
          <X className="size-3.5" /> Cancel
        </Button>
      )}
      <Button
        size="sm"
        className="h-8"
        disabled={!!progress}
        onClick={() => input.current?.click()}
        aria-label="Upload music"
        title="Upload music"
      >
        {progress ? <Loader2 className="size-3.5 animate-spin" /> : <Upload className="size-3.5" />}
        {progress ? (
          `Uploading ${Math.min(progress.done + 1, progress.total)} of ${progress.total}${progress.part > 0 ? ` · ${Math.round(progress.part * 100)}%` : ""}`
        ) : (
          <span className="max-sm:hidden">Upload</span>
        )}
      </Button>
    </>
  )
}

/** A cover, or a quiet stand-in in the colour its name picks when there's none. */
export function Cover({ src, name, className, round }: { src?: string; name: string; className?: string; round?: boolean }) {
  const shape = round ? "rounded-full" : "rounded-xl"
  if (src)
    return (
      <img
        src={src}
        alt=""
        loading="lazy"
        className={cn(
          "aspect-square w-full object-cover outline-1 -outline-offset-1 outline-black/10 dark:outline-white/10",
          shape,
          className,
        )}
      />
    )
  let h = 0
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0
  const color = `var(--chart-${(h % 5) + 1})`
  return (
    <div
      className={cn("flex aspect-square w-full items-center justify-center", shape, className)}
      style={{ backgroundColor: `color-mix(in oklab, ${color} 18%, var(--muted))`, color }}
    >
      <Disc3 className="size-1/4 opacity-70" />
    </div>
  )
}

export function AlbumGrid({ albums, tracks }: { albums: Album[]; tracks: Track[] }) {
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(160px,1fr))] gap-x-5 gap-y-7 max-sm:grid-cols-2 max-sm:gap-x-3">
      {albums.map((a) => (
        <Tile
          key={a.id}
          to={a.id}
          cover={<Cover src={a.cover} name={a.title} />}
          title={a.title}
          sub={[a.artist, a.year].filter(Boolean).join(" · ")}
          onPlay={() => playList(tracks.filter((t) => t.album_id === a.id))}
        />
      ))}
    </div>
  )
}

function Tile({ to, cover, title, sub, onPlay }: { to?: string; cover: ReactNode; title: string; sub: string; onPlay: () => void }) {
  const body = (
    <>
      <div className="relative">
        {cover}
        <button
          onClick={(e) => (e.preventDefault(), e.stopPropagation(), onPlay())}
          aria-label={`Play ${title}`}
          className="absolute right-2 bottom-2 flex size-10 items-center justify-center rounded-full bg-foreground text-background opacity-0 shadow-lg transition-opacity group-hover:opacity-100 focus-visible:opacity-100 max-md:opacity-100"
        >
          <Play className="ml-0.5 size-4 fill-current" />
        </button>
      </div>
      <div className="mt-2 truncate text-sm font-medium">{title}</div>
      <div className="truncate text-xs text-muted-foreground">{sub}</div>
    </>
  )
  return to ? (
    <Link to="/music/$id" params={{ id: to }} className="group min-w-0">
      {body}
    </Link>
  ) : (
    <div className="group min-w-0 cursor-pointer" onClick={onPlay}>
      {body}
    </div>
  )
}

function Albums() {
  const { data } = useMusic()
  const tracks = data?.tracks ?? []
  const singles = tracks.filter((t) => !t.album_id)
  return (
    <div className="flex flex-col gap-10">
      <AlbumGrid albums={data?.albums ?? []} tracks={tracks} />
      {singles.length > 0 && (
        <section>
          <h2 className="mb-3 text-sm font-semibold">Singles</h2>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(160px,1fr))] gap-x-5 gap-y-7 max-sm:grid-cols-2 max-sm:gap-x-3">
            {singles.map((t) => (
              <Tile
                key={t.id}
                cover={<Cover src={t.cover} name={t.title} />}
                title={t.title}
                sub={t.artist}
                onPlay={() => playList(singles, { start: t.id })}
              />
            ))}
          </div>
        </section>
      )}
    </div>
  )
}

function Artists() {
  const { data } = useMusic()
  const tracks = data?.tracks ?? []
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-x-5 gap-y-7 max-sm:grid-cols-2 max-sm:gap-x-3">
      {(data?.artists ?? []).map((a) => {
        const mine = tracks.filter((t) => t.artist_id === a.id)
        return (
          <Link key={a.id} to="/music/$id" params={{ id: a.id }} className="group min-w-0 text-center">
            <Cover src={mine.find((t) => t.cover)?.cover} name={a.name} round />
            <div className="mt-2 truncate text-sm font-medium">{a.name}</div>
            <div className="truncate text-xs text-muted-foreground">
              {a.albums ? `${a.albums} ${a.albums === 1 ? "album" : "albums"} · ` : ""}
              {a.tracks} {a.tracks === 1 ? "song" : "songs"}
            </div>
          </Link>
        )
      })}
    </div>
  )
}

function Playlists() {
  const { data } = useMusic()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const create = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/entities", { body: { type: "playlist", title: "New playlist" } })),
    onSuccess: (e) => {
      qc.invalidateQueries({ queryKey: musicKey })
      void navigate({ to: "/music/$id", params: { id: e.id } })
    },
  })
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(160px,1fr))] gap-x-5 gap-y-7 max-sm:grid-cols-2 max-sm:gap-x-3">
      {(data?.playlists ?? []).map((p) => (
        <Link key={p.id} to="/music/$id" params={{ id: p.id }} className="group min-w-0">
          <PlaylistCover name={p.title} />
          <div className="mt-2 truncate text-sm font-medium">{p.title}</div>
          <div className="truncate text-xs text-muted-foreground">
            {p.tracks} {p.tracks === 1 ? "song" : "songs"}
          </div>
        </Link>
      ))}
      <button
        onClick={() => create.mutate()}
        disabled={create.isPending}
        className="flex aspect-square flex-col items-center justify-center gap-2 rounded-xl border border-dashed text-sm text-muted-foreground hover:bg-accent hover:text-foreground"
      >
        <Plus className="size-5" /> New playlist
      </button>
    </div>
  )
}

export function PlaylistCover({ name, className }: { name: string; className?: string }) {
  let h = 0
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0
  const color = `var(--chart-${(h % 5) + 1})`
  return (
    <div
      className={cn("flex aspect-square w-full items-center justify-center rounded-xl", className)}
      style={{
        background: `linear-gradient(135deg, color-mix(in oklab, ${color} 35%, var(--muted)), color-mix(in oklab, ${color} 12%, var(--muted)))`,
        color,
      }}
    >
      <ListMusic className="size-1/4" />
    </div>
  )
}

/** Songs to play from: a click plays the list from there; the one playing is marked. */
export function TrackList({
  tracks,
  numbered,
  covers,
  actions,
}: {
  tracks: Track[]
  numbered?: boolean
  covers?: boolean
  actions?: (t: Track, i: number) => ReactNode
}) {
  const { track: now, playing } = usePlayer()
  return (
    <div className="-mx-2">
      {tracks.map((t, i) => {
        const on = now?.id === t.id
        return (
          <div key={t.id} className="group flex items-center gap-3 rounded-md px-2 py-1.5 text-sm hover:bg-accent/60">
            <button
              onClick={() => playList(tracks, { start: t.id })}
              className="flex min-w-0 flex-1 items-center gap-3 text-left"
              title="Play from here"
            >
              <span className="flex w-6 shrink-0 justify-end text-xs text-muted-foreground tabular-nums">
                {on && playing ? (
                  <Volume2 className="size-3.5 text-chart-4" />
                ) : (
                  <>
                    <span className="group-hover:hidden">{numbered ? t.track_number || i + 1 : i + 1}</span>
                    <Play className="hidden size-3.5 fill-current text-foreground group-hover:block" />
                  </>
                )}
              </span>
              {covers && (
                <span className="size-9 shrink-0">
                  <Cover src={t.cover} name={t.album || t.title} className="rounded-md" />
                </span>
              )}
              <span className="min-w-0 flex-1">
                <span className={cn("block truncate font-medium", on && "text-chart-4")}>{t.title}</span>
                <span className="block truncate text-xs text-muted-foreground">
                  {t.artist}
                  {covers && t.album && <span className="lg:hidden"> · {t.album}</span>}
                </span>
              </span>
              {covers && <span className="w-1/4 shrink-0 truncate text-xs text-muted-foreground max-lg:hidden">{t.album}</span>}
            </button>
            <span className="w-10 shrink-0 text-right text-xs text-muted-foreground tabular-nums">
              {t.duration ? clock(t.duration) : ""}
            </span>
            {actions?.(t, i)}
          </div>
        )
      })}
    </div>
  )
}
