import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { BarChart3, Disc3, ListMusic, Play, Plus, Shuffle, Upload, Volume2 } from "lucide-react"
import { useEffect, useRef, useState, type ReactNode } from "react"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { FilterChips, Page, PageHeader, PageTools, Section } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { pickedFromInput } from "@/features/files/api"
import { useUpload } from "@/features/files/uploads"
import { listAll, mediaMeta } from "@/features/library/api"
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

const useMusicStats = (days = 0) =>
  useQuery({
    queryKey: [...musicKey, "stats", days],
    queryFn: () => unwrap(api.GET("/api/v1/music/stats", { params: { query: { days } } })),
  })

export type MusicSearch = { tab?: "playlists" | "albums" | "artists" | "stats" }

const tabs = [
  ["songs", "Songs"],
  ["playlists", "Playlists"],
  ["albums", "Albums"],
  ["artists", "Artists"],
  ["stats", "Stats"],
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
        <Teach icon={Disc3} title="No music yet" actions={data?.folder && <UploadMusic folder={data.folder} quiet />}>
          Upload your songs and Arza sorts them by artist and album. Songs added in Files show here when they're in the Music folder. They
          count toward your storage.
        </Teach>
      ) : (
        <>
          <PageTools className="max-sm:hidden">
            <span className="text-sm text-muted-foreground tabular-nums">{data && summary(data, tab)}</span>
          </PageTools>
          {tab === "albums" && <Albums />}
          {tab === "artists" && <Artists />}
          {tab === "songs" && <TrackList tracks={tracks} covers />}
          {tab === "playlists" && <Playlists />}
          {tab === "stats" && <MusicStats tracks={tracks} />}
        </>
      )}
    </Page>
  )
}

const count = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

function summary(data: MusicLibrary, tab: NonNullable<MusicSearch["tab"]> | "songs") {
  switch (tab) {
    case "playlists":
      return data.playlists.length ? count(data.playlists.length, "playlist") : "No playlists yet"
    case "albums": {
      const singles = data.tracks.filter((t) => !t.album_id).length
      return [data.albums.length && count(data.albums.length, "album"), singles && count(singles, "single")].filter(Boolean).join(" · ")
    }
    case "artists":
      return count(data.artists.length, "artist")
    case "stats":
      return "Listening history"
    default:
      return count(data.tracks.length, "song")
  }
}

function UploadMusic({ folder, quiet }: { folder: string; quiet?: boolean }) {
  const upload = useUpload(folder)
  const input = useRef<HTMLInputElement>(null)
  return (
    <>
      <input
        ref={input}
        type="file"
        accept="audio/*,.mp3,.m4a,.flac,.ogg,.opus"
        multiple
        hidden
        onChange={(e) => {
          upload(
            pickedFromInput(
              [...(e.target.files ?? [])].filter((f) => f.type.startsWith("audio/") || /\.(mp3|m4a|aac|flac|ogg|opus|wav)$/i.test(f.name)),
            ),
          )
          e.target.value = ""
        }}
      />
      <Button
        size="sm"
        variant={quiet ? "outline" : "default"}
        className="h-8"
        onClick={() => input.current?.click()}
        aria-label="Upload music"
        title="Upload music"
      >
        <Upload className="size-3.5" />
        <span className="max-sm:hidden">Upload</span>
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
  const albums = data?.albums ?? []
  return (
    <>
      {albums.length > 0 && <AlbumGrid albums={albums} tracks={tracks} />}
      {singles.length > 0 && (
        <Section title="Singles" className={cn(albums.length === 0 && "mt-0")}>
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
        </Section>
      )}
    </>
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

function MusicStats({ tracks }: { tracks: Track[] }) {
  const [days, setDays] = useState<"0" | "30" | "7">("30")
  const { data } = useMusicStats(Number(days))
  const byId = new Map(tracks.map((t) => [t.id, t]))

  const fmtHours = (secs: number) => {
    const mins = Math.round(secs / 60)
    if (mins < 60) return `${mins} min`
    const h = Math.floor(mins / 60)
    const rem = mins % 60
    return rem ? `${h}h ${rem}m` : `${h}h`
  }

  return (
    <div className="space-y-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <div className="font-serif text-[40px] leading-none font-medium tracking-tight tabular-nums">
            {data ? count(data.total_plays, "play") : "—"}
          </div>
          {data && data.total_plays > 0 && (
            <div className="mt-1 text-sm text-muted-foreground tabular-nums">
              {fmtHours(data.total_seconds)} across {count(data.unique_tracks, "song")}
            </div>
          )}
        </div>
        <FilterChips
          value={days}
          onChange={setDays}
          options={[
            { id: "7", label: "7 days" },
            { id: "30", label: "30 days" },
            { id: "0", label: "All time" },
          ]}
        />
      </div>

      {data && data.total_plays === 0 ? (
        <Teach icon={BarChart3} title="No plays recorded yet">
          Plays are logged automatically once you listen to a song for 30 seconds.
        </Teach>
      ) : (
        data && (
          <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
            <Section title="Top songs" className="mt-0">
              <div className="divide-y rounded-xl border">
                {(data.top_tracks ?? []).slice(0, 10).map((st, i) => {
                  const playable = byId.get(st.track_id)
                  return (
                    <button
                      key={st.track_id}
                      disabled={!playable}
                      onClick={() => playable && playList(tracks, { start: playable.id })}
                      className="flex w-full items-center gap-3 px-3 py-2 text-left text-sm hover:bg-accent/60 disabled:opacity-60"
                    >
                      <span className="w-5 shrink-0 text-right text-xs text-muted-foreground tabular-nums">{i + 1}</span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-medium">{st.title}</span>
                        {st.artist && <span className="block truncate text-xs text-muted-foreground">{st.artist}</span>}
                      </span>
                      <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{count(st.plays, "play")}</span>
                    </button>
                  )
                })}
              </div>
            </Section>
            <div className="space-y-8">
              {(data.top_artists ?? []).length > 0 && (
                <Section title="Top artists" className="mt-0">
                  <div className="divide-y rounded-xl border">
                    {(data.top_artists ?? []).slice(0, 8).map((a, i) => (
                      <div key={a.artist_id || a.name} className="flex items-center gap-3 px-3 py-2 text-sm">
                        <span className="w-5 shrink-0 text-right text-xs text-muted-foreground tabular-nums">{i + 1}</span>
                        {a.artist_id ? (
                          <Link
                            to="/music/$id"
                            params={{ id: a.artist_id }}
                            className="min-w-0 flex-1 truncate font-medium hover:underline"
                          >
                            {a.name}
                          </Link>
                        ) : (
                          <span className="min-w-0 flex-1 truncate font-medium">{a.name}</span>
                        )}
                        <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{count(a.plays, "play")}</span>
                      </div>
                    ))}
                  </div>
                </Section>
              )}
              {(data.recent ?? []).length > 0 && (
                <Section title="Recently played" className="mt-0">
                  <div className="divide-y rounded-xl border">
                    {(data.recent ?? []).slice(0, 8).map((r, i) => {
                      const playable = byId.get(r.track_id)
                      return (
                        <button
                          key={`${r.track_id}-${i}`}
                          disabled={!playable}
                          onClick={() => playable && playList(tracks, { start: playable.id })}
                          className="flex w-full items-center gap-3 px-3 py-2 text-left text-sm hover:bg-accent/60 disabled:opacity-60"
                        >
                          <span className="min-w-0 flex-1">
                            <span className="block truncate font-medium">{r.title}</span>
                            {r.artist && <span className="block truncate text-xs text-muted-foreground">{r.artist}</span>}
                          </span>
                          <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                            {new Date(r.played_at).toLocaleDateString(undefined, { month: "short", day: "numeric" })}
                          </span>
                        </button>
                      )
                    })}
                  </div>
                </Section>
              )}
            </div>
          </div>
        )
      )}
    </div>
  )
}

export function TrackList({
  tracks,
  numbered,
  covers,
  actions,
  highlight,
}: {
  tracks: Track[]
  numbered?: boolean
  covers?: boolean
  actions?: (t: Track, i: number) => ReactNode
  highlight?: string
}) {
  const { track: now, playing } = usePlayer()
  const { data: stats } = useMusicStats(0)
  const plays = stats?.track_counts ?? {}
  const list = useRef<HTMLDivElement>(null)
  const shown = tracks.some((t) => t.id === highlight)
  useEffect(() => {
    if (shown) list.current?.querySelector(`[data-track="${highlight}"]`)?.scrollIntoView({ block: "center" })
  }, [highlight, shown])
  return (
    <div ref={list} className="-mx-2">
      {tracks.map((t, i) => {
        const on = now?.id === t.id
        return (
          <div
            key={t.id}
            data-track={t.id}
            className={cn(
              "group flex items-center gap-3 rounded-md px-2 py-1.5 text-sm hover:bg-accent/60",
              t.id === highlight && "bg-accent",
            )}
          >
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
            {plays[t.id] ? <span className="shrink-0 text-xs text-muted-foreground tabular-nums max-sm:hidden">{plays[t.id]}</span> : null}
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
