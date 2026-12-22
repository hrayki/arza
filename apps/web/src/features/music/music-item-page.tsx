import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { ArrowDown, ArrowUp, Play, Shuffle, Trash2, X } from "lucide-react"
import { useMemo, type ReactNode } from "react"
import { useEntity } from "@/api/hooks"
import { isOneOf, type EntityOf } from "@/api/items"
import type { AlbumTrack, Song } from "@/api/schema"
import { BackLink, Page, Tag, TopBar } from "@/components/page"
import { NotFound } from "@/components/route-error"
import { TitleField } from "@/components/saving"
import { Button } from "@/components/ui/button"
import { clock } from "@/lib/clock"
import { useDocumentTitle } from "@/lib/document-title"
import { useRemove } from "@/lib/remove"
import { lookOf } from "@/lib/type-icon"
import { cn, plural } from "@/lib/utils"
import { Cover, PlaylistCover } from "./covers"
import { AlbumTiles } from "./music-page"
import { playQueue } from "./player"
import { AddToPlaylist, useArrange } from "./playlists"
import { SongRows } from "./song-rows"
import { coverOf, queueOf, songCover, useAllSongs, useMusic, type SongsView } from "./songs"

const musicTypes = ["album", "artist", "playlist", "track"] as const

type MusicItem = EntityOf<(typeof musicTypes)[number]>

function viewOf({ type, id }: MusicItem): SongsView {
  switch (type) {
    case "album":
      return { album_id: id }
    case "artist":
      return { artist_id: id }
    case "playlist":
      return { playlist_id: id }
    case "track":
      return { ids: [id] }
  }
}

export function MusicItemPage() {
  const { id } = useParams({ from: "/app/music/$id" })
  const { data: item } = useEntity(id)
  useDocumentTitle(item?.title)
  if (!item) return null
  if (!isOneOf(item, musicTypes)) return <NotFound />
  return (
    <Page bar={<TopBar back={<BackLink to="/music" label="Music" />} />}>
      <Item key={id} item={item} />
    </Page>
  )
}

function Item({ item }: { item: MusicItem }) {
  const { track } = useSearch({ from: "/app/music/$id" })
  const { data } = useAllSongs(viewOf(item))
  const { data: library } = useMusic(item.type === "album" || item.type === "artist")
  const songs = data?.songs
  const queue = useMemo(() => queueOf(songs ?? []), [songs])
  const albums = useMemo(() => {
    const ids = new Set(songs?.map((s) => s.album_id))
    return (library?.albums ?? []).filter((a) => ids.has(a.id)).sort((a, b) => (b.year ?? 0) - (a.year ?? 0))
  }, [library, songs])
  if (!songs) return null

  const album = item.type === "album" ? albums.find((a) => a.id === item.id) : undefined
  const single = item.type === "track" ? songs[0] : undefined
  const by = album ?? single
  const covered = songs.find((s) => songCover(s))
  const cover = (album && coverOf(album)) || (covered && songCover(covered))
  const minutes = Math.round((data?.seconds ?? 0) / 60)
  const about = [
    album?.year,
    item.type === "album" && item.metadata.label,
    item.type === "artist" && albums.length > 0 && plural(albums.length, "album"),
    item.type === "track"
      ? single && single.duration > 0 && clock(single.duration)
      : `${plural(songs.length, "song")}${minutes ? `, ${minutes} min` : ""}`,
  ].filter(Boolean)
  const genres = item.type === "album" ? (item.metadata.genres ?? []) : []
  const title = "font-serif text-[32px] leading-tight font-medium tracking-tight italic max-sm:text-[24px]"
  return (
    <>
      <div className="flex items-end gap-7 max-sm:flex-col max-sm:items-start max-sm:gap-4">
        <div className={cn("w-56 shrink-0 shadow-xl shadow-black/10 max-sm:w-44", item.type === "artist" ? "rounded-full" : "rounded-xl")}>
          {item.type === "playlist" ? (
            <PlaylistCover name={item.title} />
          ) : (
            <Cover src={cover} name={single?.album || item.title} round={item.type === "artist"} />
          )}
        </div>
        <div className="w-full min-w-0 sm:flex-1">
          <div className="text-xs font-medium text-muted-foreground">
            {(item.type === "album" && item.metadata.album_type) || lookOf(item.type).name}
          </div>
          {item.type === "playlist" ? (
            <div className="mt-1 flex">
              <TitleField item={item} required className={title} />
            </div>
          ) : (
            <h1 className={cn("mt-1 text-balance break-words", title)}>{item.title}</h1>
          )}
          <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted-foreground">
            {by?.artist_id && (
              <Link to="/music/$id" params={{ id: by.artist_id }} className="font-medium text-foreground hover:underline">
                {by.artist}
              </Link>
            )}
            {single?.album_id && (
              <Link to="/music/$id" params={{ id: single.album_id }} className="hover:text-foreground hover:underline">
                {single.album}
              </Link>
            )}
            {about.map((words) => (
              <span key={String(words)}>{words}</span>
            ))}
          </div>
          {genres.length > 0 && (
            <div className="mt-3 flex flex-wrap gap-1">
              {genres.map((g) => (
                <Tag key={g}>{g}</Tag>
              ))}
            </div>
          )}
          <div className="mt-5 flex flex-wrap gap-2">
            <Button className="rounded-full px-5" disabled={!songs.length} onClick={() => void playQueue(queue)}>
              <Play className="size-4 fill-current" /> Play
            </Button>
            {item.type !== "track" && (
              <Button
                variant="outline"
                className="rounded-full"
                disabled={!songs.length}
                onClick={() => void playQueue(queue, { shuffle: true })}
              >
                <Shuffle className="size-4" /> Shuffle
              </Button>
            )}
            {item.type === "playlist" && <DeletePlaylist playlist={item} />}
          </div>
        </div>
      </div>
      {item.type === "artist" && albums.length > 0 && (
        <section className="mt-10">
          <h2 className="mb-4 text-sm font-semibold">Albums</h2>
          <AlbumTiles albums={albums} />
        </section>
      )}
      <section className="mt-10">
        {item.type === "artist" && <h2 className="mb-3 text-sm font-semibold">Songs</h2>}
        {songs.length === 0 && <p className="text-sm text-muted-foreground">{nothing[item.type]}</p>}
        {item.type === "playlist" ? (
          <PlaylistSongs id={item.id} songs={songs} reveal={track} />
        ) : (
          <SongRows
            count={songs.length}
            at={(i) => songs[i]}
            queue={queue}
            onAlbum={item.type === "album"}
            reveal={track ? songs.findIndex((s) => s.id === track) : undefined}
            actions={(song) => <AddToPlaylist song={song} />}
          />
        )}
        {item.type === "album" && songs.length > 0 && <Missing listed={item.metadata.tracks ?? []} songs={songs} />}
        {item.type === "album" && item.metadata.attribution && (
          <p className="mt-10 text-xs text-muted-foreground">{item.metadata.attribution}</p>
        )}
      </section>
    </>
  )
}

const nothing: Record<MusicItem["type"], string> = {
  album: "None of this album's songs are in your Music folder.",
  artist: "None of this artist's songs are in your Music folder.",
  playlist: "Empty for now: add songs from an album or artist, or ask Arza to fill it.",
  track: "This song's file isn't in your Music folder, so it can't be played here.",
}

function DeletePlaylist({ playlist }: { playlist: EntityOf<"playlist"> }) {
  const remove = useRemove()
  const navigate = useNavigate()
  return (
    <Button
      variant="ghost"
      className="rounded-full text-muted-foreground"
      onClick={() => void remove(playlist, () => void navigate({ to: "/music", search: { tab: "playlists" } }))}
    >
      <Trash2 className="size-4" /> Delete
    </Button>
  )
}

function PlaylistSongs({ id, songs, reveal }: { id: string; songs: Song[]; reveal?: string }) {
  const { move, takeOut } = useArrange(id)
  const queue = useMemo(() => queueOf(songs), [songs])
  return (
    <SongRows
      count={songs.length}
      at={(i) => songs[i]}
      queue={queue}
      reveal={reveal ? songs.findIndex((s) => s.id === reveal) : undefined}
      actions={(song, i) => (
        <span className="flex shrink-0 opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 max-md:opacity-100">
          <IconButton label="Up" disabled={i === 0} onClick={() => move(song, songs[i - 1], false)}>
            <ArrowUp className="size-3.5" />
          </IconButton>
          <IconButton label="Down" disabled={i === songs.length - 1} onClick={() => move(song, songs[i + 1], true)}>
            <ArrowDown className="size-3.5" />
          </IconButton>
          <IconButton label="Take it out" onClick={() => takeOut(song, songs[i + 1])}>
            <X className="size-3.5" />
          </IconButton>
        </span>
      )}
    />
  )
}

const nameKey = (name: string) => name.toLowerCase().replace(/[^a-z0-9\u0080-\uffff]/g, "")

function Missing({ listed, songs }: { listed: AlbumTrack[]; songs: Song[] }) {
  const have = new Set(songs.map((s) => nameKey(s.title)))
  const missing = listed.filter((t) => t.title && !have.has(nameKey(t.title)))
  if (missing.length === 0) return null
  return (
    <div className="mt-6">
      <h2 className="mb-1 text-xs font-medium text-muted-foreground">Also on this album, not in your music</h2>
      <div className="-mx-2">
        {missing.map(({ n, title, ms }) => (
          <div key={`${n} ${title}`} className="flex items-center gap-3 px-2 py-1.5 text-sm text-muted-foreground/70">
            <span className="w-6 shrink-0 text-right text-xs tabular-nums">{n}</span>
            <span className="min-w-0 flex-1 truncate">{title}</span>
            <span className="w-10 shrink-0 text-right text-xs tabular-nums">{ms ? clock(ms / 1000) : ""}</span>
            <span className="w-6 shrink-0" />
          </div>
        ))}
      </div>
    </div>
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
  children: ReactNode
}) {
  return (
    <button
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      className="rounded-[3px] p-1 text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-30 max-md:p-2.5"
    >
      {children}
    </button>
  )
}
