import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { MoreHorizontal } from "lucide-react"
import { useMemo } from "react"
import { ApiError } from "@/api/client"
import { useEntity } from "@/api/hooks"
import { isOneOf, type EntityOf } from "@/api/items"
import type { AlbumTrack, Song } from "@/api/schema"
import { HideOrDelete } from "@/components/item-menu"
import { BackLink, barButton, Page, Section, Tag, TopBar } from "@/components/page"
import { useBelongsTo } from "@/components/places"
import { Missing } from "@/components/route-error"
import { TitleField } from "@/components/saving"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { dropdownParts } from "@/components/ui/menu-parts"
import { clock } from "@/lib/clock"
import { useDocumentTitle } from "@/lib/document-title"
import { lookOf } from "@/lib/type-icon"
import { cn, plural } from "@/lib/utils"
import { Cover, PlaylistCover } from "./covers"
import { inWords } from "./lengths"
import { AlbumTiles, PlayBoth } from "./music-page"
import { playQueue } from "./player"
import { SongMenu, useArrange } from "./playlists"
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
  const { data: item, error } = useEntity(id)
  useBelongsTo("/music")
  useDocumentTitle(item?.title)
  const back = <BackLink to="/music" label="Music" />
  if ((error instanceof ApiError && error.status === 404) || (item && !isOneOf(item, musicTypes)))
    return (
      <Page bar={<TopBar back={back} />}>
        <Missing what="music" to="/music" place="Music" />
      </Page>
    )
  if (!item || !isOneOf(item, musicTypes)) return <Page bar={<TopBar back={back} />}>{null}</Page>
  return (
    <Page key={id} bar={<TopBar back={back}>{item.type === "playlist" && <PlaylistMenu playlist={item} />}</TopBar>}>
      <Item item={item} />
    </Page>
  )
}

function PlaylistMenu({ playlist }: { playlist: EntityOf<"playlist"> }) {
  const navigate = useNavigate()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className={barButton} title="More" aria-label="More">
          <MoreHorizontal />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <HideOrDelete parts={dropdownParts} item={playlist} gone={() => void navigate({ to: "/music", search: { tab: "playlists" } })} />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

const titled = "font-serif text-[40px] leading-[1.2] font-medium tracking-tight italic text-balance max-md:text-center max-md:text-[24px]"

function Item({ item }: { item: MusicItem }) {
  const { track } = useSearch({ from: "/app/music/$id" })
  const { data } = useAllSongs(viewOf(item))
  const { data: library } = useMusic()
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
  const seconds = data?.seconds ?? 0
  const facts = [
    by?.artist_id && (
      <Link key="artist" to="/music/$id" params={{ id: by.artist_id }} className="font-medium text-foreground hover:underline">
        {by.artist}
      </Link>
    ),
    single?.album_id && (
      <Link key="album" to="/music/$id" params={{ id: single.album_id }} className="hover:text-foreground hover:underline">
        {single.album}
      </Link>
    ),
    album?.year,
    item.type === "album" && item.metadata.label,
    item.type === "artist" && albums.length > 0 && plural(albums.length, "album"),
    item.type === "track" ? single && single.duration > 0 && clock(single.duration) : plural(songs.length, "song"),
    item.type !== "track" && seconds >= 60 && inWords(seconds),
  ].filter(Boolean)
  const genres = item.type === "album" ? (item.metadata.genres ?? []) : []
  const reveal = track ? songs.findIndex((s) => s.id === track) : undefined
  return (
    <>
      <div className="flex items-end gap-8 max-md:flex-col max-md:items-center max-md:gap-4">
        <div className={cn("w-60 shrink-0 max-md:w-52", item.type === "artist" ? "rounded-full" : "rounded-xl shadow-lg")}>
          {item.type === "playlist" ? (
            <PlaylistCover name={item.title} covers={library?.playlists.find((p) => p.id === item.id)?.covers} />
          ) : (
            <Cover src={cover} name={single?.album || item.title} round={item.type === "artist"} />
          )}
        </div>
        <div className="w-full min-w-0 flex-1">
          <p className="text-[13px] text-muted-foreground max-md:hidden">
            {(item.type === "album" && item.metadata.album_type) || lookOf(item.type).name}
          </p>
          {item.type === "playlist" ? (
            <TitleField item={item} required className={cn("block", titled)} />
          ) : (
            <h1 className={cn("break-words", titled)}>{item.title}</h1>
          )}
          <p className="mt-1.5 flex flex-wrap items-center gap-x-1.5 text-[15px] text-muted-foreground tabular-nums max-md:justify-center">
            {facts.map((fact, i) => (
              <span key={i} className="flex gap-x-1.5">
                {i > 0 && <span aria-hidden>·</span>}
                {fact}
              </span>
            ))}
          </p>
          {genres.length > 0 && (
            <div className="mt-3 flex flex-wrap gap-1 max-md:justify-center">
              {genres.map((g) => (
                <Tag key={g}>{g}</Tag>
              ))}
            </div>
          )}
          <div className="mt-5 flex flex-wrap gap-2 max-md:justify-center">
            <PlayBoth
              disabled={!songs.length}
              onPlay={() => void playQueue(queue)}
              onShuffle={item.type === "track" ? undefined : () => void playQueue(queue, { shuffle: true })}
            />
          </div>
        </div>
      </div>
      {item.type === "artist" && albums.length > 0 && (
        <Section title="Albums">
          <AlbumTiles albums={albums} by={false} />
        </Section>
      )}
      <Section title={item.type === "artist" ? "Songs" : undefined}>
        {songs.length === 0 && <p className="text-[15px] text-muted-foreground">{nothing[item.type]}</p>}
        {item.type === "playlist" ? (
          <PlaylistSongs id={item.id} songs={songs} reveal={reveal} />
        ) : (
          <SongRows
            count={songs.length}
            at={(i) => songs[i]}
            queue={queue}
            onAlbum={item.type === "album"}
            reveal={reveal}
            menu={(song) => <SongMenu song={song} home={item.id} />}
          />
        )}
        {item.type === "album" && songs.length > 0 && <NotHere listed={item.metadata.tracks ?? []} songs={songs} />}
        {item.type === "album" && item.metadata.attribution && (
          <p className="mt-10 text-xs text-muted-foreground">{item.metadata.attribution}</p>
        )}
      </Section>
    </>
  )
}

const nothing: Record<MusicItem["type"], string> = {
  album: "None of this album's songs are in your Music folder.",
  artist: "None of this artist's songs are in your Music folder.",
  playlist: "Nothing in it yet. Every song has “Add to a playlist” in its menu.",
  track: "This song's file isn't in your Music folder, so it can't be played here.",
}

function PlaylistSongs({ id, songs, reveal }: { id: string; songs: Song[]; reveal?: number }) {
  const { move, takeOut } = useArrange(id)
  const queue = useMemo(() => queueOf(songs), [songs])
  return (
    <SongRows
      count={songs.length}
      at={(i) => songs[i]}
      queue={queue}
      reveal={reveal}
      onMove={move}
      menu={(song, i) => (
        <SongMenu song={song} home={id}>
          <DropdownMenuSeparator />
          <DropdownMenuItem disabled={i === 0} onSelect={() => move(song, songs[i - 1], false)}>
            Move up
          </DropdownMenuItem>
          <DropdownMenuItem disabled={i === songs.length - 1} onSelect={() => move(song, songs[i + 1], true)}>
            Move down
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => takeOut(song, songs[i + 1])}>Take it out</DropdownMenuItem>
        </SongMenu>
      )}
    />
  )
}

const nameKey = (name: string) => name.toLowerCase().replace(/[^a-z0-9\u0080-\uffff]/g, "")

function NotHere({ listed, songs }: { listed: AlbumTrack[]; songs: Song[] }) {
  const have = new Set(songs.map((s) => nameKey(s.title)))
  const missing = listed.filter((t) => t.title && !have.has(nameKey(t.title)))
  if (missing.length === 0) return null
  return (
    <div className="mt-6">
      <h3 className="mb-1 text-[13px] text-muted-foreground">Also on this album, not in your music</h3>
      {missing.map(({ n, title, ms }) => (
        <div key={`${n} ${title}`} className="flex items-center gap-3 py-1.5 text-[15px] text-muted-foreground">
          <span className="w-7 shrink-0 text-right text-[13px] tabular-nums max-md:w-5">{n}</span>
          <span className="min-w-0 flex-1 truncate">{title}</span>
          <span className="w-12 shrink-0 text-right text-[13px] tabular-nums md:mr-11">{ms ? clock(ms / 1000) : ""}</span>
        </div>
      ))}
    </div>
  )
}
