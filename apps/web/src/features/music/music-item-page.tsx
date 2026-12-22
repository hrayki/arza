import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { ArrowDown, ArrowUp, ListPlus, Play, Shuffle, Trash2, X } from "lucide-react"
import { toast } from "sonner"
import { cn } from "@/lib/utils"
import { api, unwrap } from "@/api/client"
import { getItem } from "@/api/items"
import { keys, refresh } from "@/api/keys"
import type { EntityType } from "@/api/schema"
import { confirmAction } from "@/components/confirm"
import { BackLink, Page, Tag, TopBar } from "@/components/page"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { clock } from "./player-bar"
import { AlbumGrid, Cover, loadMusic, playlistOrder, PlaylistCover, TrackList, useMusic, type Album } from "./music-page"
import { playList, type Track } from "./player"
import { coverOf } from "@/features/library/api"
import { useDocumentTitle } from "@/lib/document-title"
import { lookOf } from "@/lib/type-icon"

const itemKey = (id: string) => [...keys.music, id] as const

type MissingTrack = { number?: string; title: string; duration?: number }

type MusicList = {
  type: EntityType
  title: string
  artist?: string
  artist_id?: string
  year?: number
  cover?: string
  tracks: Track[]
  kind?: string
  genres?: string[]
  label?: string
  missing?: MissingTrack[]
  albums?: Album[]
  attribution?: string
}

const songKey = (t: string) => t.toLowerCase().replace(/[^a-z0-9\u0080-\uffff]/g, "")

async function musicItem(id: string, qc: QueryClient): Promise<MusicList> {
  const [item, lib] = await Promise.all([getItem(id), qc.fetchQuery({ queryKey: keys.music, queryFn: loadMusic, staleTime: 5_000 })])
  const out: MusicList = { type: item.type, title: item.title, tracks: [] }
  if (item.type === "album") {
    const { album_type, label, attribution, genres, year, tracks = [] } = item.metadata
    const by = item.properties.artist
    const artist = by && lib.artistNames.get(by)
    Object.assign(out, { kind: album_type, label, attribution, genres, cover: coverOf(item) } satisfies Partial<MusicList>)
    out.year = year || lib.albums.find((a) => a.id === id)?.year
    if (artist) Object.assign(out, { artist, artist_id: by } satisfies Partial<MusicList>)
    out.tracks = lib.tracks
      .filter((t) => t.album_id === id)
      .sort((a, b) => (a.disc_number ?? 0) - (b.disc_number ?? 0) || (a.track_number ?? 0) - (b.track_number ?? 0))
    const have = new Set(out.tracks.map((t) => songKey(t.title)))
    if (out.tracks.length > 0)
      out.missing = tracks.flatMap(({ n, title, ms }) =>
        title && !have.has(songKey(title)) ? [{ number: n, title, duration: ms && ms / 1000 }] : [],
      )
  } else if (item.type === "artist") {
    const albums = new Map<string, Album>()
    for (const t of lib.tracks) {
      if (t.artist_id !== id) continue
      out.tracks.push(t)
      if (!t.album_id) continue
      let a = albums.get(t.album_id)
      if (!a) {
        const year = lib.albums.find((x) => x.id === t.album_id)?.year
        a = { id: t.album_id, title: t.album ?? "", artist: t.artist, artist_id: t.artist_id, cover: t.cover, year, tracks: 0 }
        albums.set(t.album_id, a)
      }
      a.tracks++
    }
    out.albums = [...albums.values()].sort((a, b) => (b.year ?? 0) - (a.year ?? 0))
  } else if (item.type === "playlist") {
    const byId = new Map(lib.tracks.map((t) => [t.id, t]))
    out.tracks = (await playlistOrder(id)).flatMap((t) => byId.get(t) ?? [])
  }
  if (!out.cover && out.tracks.length > 0) out.cover = out.tracks[0].cover
  return out
}

/** An album, artist or playlist of the user's own music, with its tracks. */
export function MusicItemPage() {
  const { id } = useParams({ from: "/app/music/$id" })
  const { track } = useSearch({ from: "/app/music/$id" })
  const qc = useQueryClient()
  const { data } = useQuery({
    queryKey: itemKey(id),
    queryFn: () => musicItem(id, qc),
  })
  const setTracks = useMutation({
    mutationFn: (tracks: string[]) =>
      unwrap(api.PUT("/api/v1/playlists/{id}/tracks", { params: { path: { id } }, body: { track_ids: tracks } })),
    onSuccess: () => refresh(qc, "playlist"),
    onError: (e) => toast.error(e instanceof Error ? e.message : "Couldn't change it"),
  })
  const navigate = useNavigate()
  const rename = useMutation({
    mutationFn: (title: string) => unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { title } })),
    onSuccess: () => refresh(qc, "playlist"),
  })
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id } } })),
    onSuccess: () => {
      refresh(qc, "playlist")
      void navigate({ to: "/music" })
    },
  })
  useDocumentTitle(data?.title)
  if (!data) return null
  const { tracks } = data
  const playlist = data.type === "playlist"
  const ids = tracks.map((t) => t.id)
  const move = (i: number, by: number) => {
    const next = [...ids]
    const [t] = next.splice(i, 1)
    next.splice(i + by, 0, t)
    setTracks.mutate(next)
  }
  const label = data.kind || lookOf(data.type).name
  const minutes = Math.round(tracks.reduce((n, t) => n + (t.duration ?? 0), 0) / 60)
  const missing = data.missing ?? []
  const albums = data.albums ?? []
  const meta = [
    data.type === "album" && data.year,
    data.type === "album" && data.label,
    `${tracks.length} ${tracks.length === 1 ? "song" : "songs"}${minutes ? `, ${minutes} min` : ""}`,
  ].filter(Boolean)
  return (
    <Page bar={<TopBar back={<BackLink to="/music" label="Music" />} />}>
      <div className="flex items-end gap-7 max-sm:flex-col max-sm:items-start max-sm:gap-4">
        <div className={cn("w-56 shrink-0 shadow-xl shadow-black/10 max-sm:w-44", data.type === "artist" ? "rounded-full" : "rounded-xl")}>
          {playlist ? <PlaylistCover name={data.title} /> : <Cover src={data.cover} name={data.title} round={data.type === "artist"} />}
        </div>
        <div className="min-w-0 flex-1">
          <div className="text-xs font-medium text-muted-foreground">{label}</div>
          {playlist ? (
            <input
              key={data.title}
              defaultValue={data.title}
              aria-label="Playlist name"
              onBlur={(e) => e.target.value.trim() && e.target.value.trim() !== data.title && rename.mutate(e.target.value.trim())}
              onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
              className="mt-1 w-full bg-transparent font-serif text-[32px] leading-tight font-medium tracking-tight italic outline-none max-sm:text-[24px]"
            />
          ) : (
            <h1 className="mt-1 font-serif text-[32px] leading-tight font-medium tracking-tight text-balance italic max-sm:text-[24px]">
              {data.title}
            </h1>
          )}
          <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted-foreground">
            {data.artist &&
              (data.artist_id ? (
                <Link to="/music/$id" params={{ id: data.artist_id }} className="font-medium text-foreground hover:underline">
                  {data.artist}
                </Link>
              ) : (
                <span className="font-medium text-foreground">{data.artist}</span>
              ))}
            {data.type === "artist" && albums.length > 0 && (
              <span>
                {albums.length} {albums.length === 1 ? "album" : "albums"}
              </span>
            )}
            {meta.map((m) => (
              <span key={String(m)}>{m}</span>
            ))}
          </div>
          {(data.genres ?? []).length > 0 && (
            <div className="mt-3 flex flex-wrap gap-1">
              {(data.genres ?? []).map((g) => (
                <Tag key={g}>{g}</Tag>
              ))}
            </div>
          )}
          <div className="mt-5 flex flex-wrap gap-2">
            <Button className="rounded-full px-5" disabled={!tracks.length} onClick={() => playList(tracks)}>
              <Play className="size-4 fill-current" /> Play
            </Button>
            <Button
              variant="outline"
              className="rounded-full"
              disabled={!tracks.length}
              onClick={() => playList(tracks, { shuffle: true })}
            >
              <Shuffle className="size-4" /> Shuffle
            </Button>
            {playlist && (
              <Button
                variant="ghost"
                className="rounded-full text-muted-foreground"
                onClick={async () => {
                  if (
                    await confirmAction(`Delete ${data.title}?`, {
                      body: "The songs stay in your music.",
                      action: "Delete",
                      destructive: true,
                    })
                  )
                    remove.mutate()
                }}
              >
                <Trash2 className="size-4" /> Delete
              </Button>
            )}
          </div>
        </div>
      </div>
      {data.type === "artist" && albums.length > 0 && (
        <section className="mt-10">
          <h2 className="mb-4 text-sm font-semibold">Albums</h2>
          <AlbumGrid albums={albums} tracks={tracks} />
        </section>
      )}
      <section className="mt-10">
        {data.type === "artist" && <h2 className="mb-3 text-sm font-semibold">Songs</h2>}
        {playlist && !tracks.length && (
          <p className="text-sm text-muted-foreground">Empty for now: add songs from an album or artist, or ask Arza to fill it.</p>
        )}
        <TrackList
          tracks={tracks}
          numbered={data.type === "album"}
          covers={data.type !== "album"}
          highlight={track}
          actions={(t, i) =>
            playlist ? (
              <span className="flex shrink-0 opacity-0 group-hover:opacity-100 max-md:opacity-100">
                <IconButton label="Up" disabled={i === 0} onClick={() => move(i, -1)}>
                  <ArrowUp className="size-3.5" />
                </IconButton>
                <IconButton label="Down" disabled={i === tracks.length - 1} onClick={() => move(i, 1)}>
                  <ArrowDown className="size-3.5" />
                </IconButton>
                <IconButton label="Take it out" onClick={() => setTracks.mutate(ids.filter((x) => x !== t.id))}>
                  <X className="size-3.5" />
                </IconButton>
              </span>
            ) : (
              <AddToPlaylist track={t} />
            )
          }
        />
        {missing.length > 0 && (
          <div className="mt-6">
            <h2 className="mb-1 text-xs font-medium text-muted-foreground">Also on this album, not in your music</h2>
            <div className="-mx-2">
              {missing.map((m) => (
                <div key={`${m.number} ${m.title}`} className="flex items-center gap-3 px-2 py-1.5 text-sm text-muted-foreground/70">
                  <span className="w-6 shrink-0 text-right text-xs tabular-nums">{m.number}</span>
                  <span className="min-w-0 flex-1 truncate">{m.title}</span>
                  <span className="w-10 shrink-0 text-right text-xs tabular-nums">{m.duration ? clock(m.duration) : ""}</span>
                  <span className="w-6 shrink-0" />
                </div>
              ))}
            </div>
          </div>
        )}
        {data.attribution && <p className="mt-10 text-xs text-muted-foreground">{data.attribution}</p>}
      </section>
    </Page>
  )
}

function IconButton({
  label,
  disabled,
  onClick,
  children,
}: {
  label: string
  disabled?: boolean
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <button
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      className="rounded-[3px] p-1 text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-30"
    >
      {children}
    </button>
  )
}

function AddToPlaylist({ track }: { track: Track }) {
  const qc = useQueryClient()
  const { data } = useMusic()
  const playlists = data?.playlists ?? []
  const add = useMutation({
    mutationFn: async (playlist: string) => {
      const ids = await playlistOrder(playlist)
      if (!ids.includes(track.id))
        await unwrap(
          api.PUT("/api/v1/playlists/{id}/tracks", { params: { path: { id: playlist } }, body: { track_ids: [...ids, track.id] } }),
        )
      return playlists.find((p) => p.id === playlist)
    },
    onSuccess: (r) => {
      refresh(qc, "playlist")
      toast.success(`Added to ${r?.title ?? "the playlist"}`)
    },
  })
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          aria-label="Add to a playlist"
          title="Add to a playlist"
          className="rounded-[3px] p-1 text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent hover:text-foreground max-md:opacity-100"
        >
          <ListPlus className="size-3.5" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuLabel>Add to a playlist</DropdownMenuLabel>
        {playlists.length === 0 && <DropdownMenuItem disabled>No playlists yet (Music → Playlists)</DropdownMenuItem>}
        {playlists.map((p) => (
          <DropdownMenuItem key={p.id} onSelect={() => add.mutate(p.id)}>
            {p.title}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
