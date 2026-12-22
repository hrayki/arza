import { useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { Disc3, ListMusic, Play, Shuffle, Upload } from "lucide-react"
import { useMemo, type ReactNode } from "react"
import type { MusicAlbum, MusicArtist, MusicPlaylist, SongSort } from "@/api/schema"
import { Page, PageHeader, PageTools, Section, SortBy } from "@/components/page"
import type { PageAct } from "@/components/page-acts"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { fitting, Tiles } from "@/components/virtual"
import { pickedFromInput } from "@/features/files/api"
import { useUpload } from "@/features/files/uploads"
import { useKeptScroll } from "@/lib/kept-scroll"
import { usePaged } from "@/lib/paged"
import { pickFiles } from "@/lib/pick-files"
import { oneOf, stored } from "@/lib/stored"
import { useIsMobile } from "@/lib/use-mobile"
import { plural } from "@/lib/utils"
import { Cover, PlaylistCover } from "./covers"
import { inWords } from "./lengths"
import { MusicStats } from "./music-stats"
import { playQueue } from "./player"
import { SongMenu, useNewPlaylist } from "./playlists"
import { SongRows } from "./song-rows"
import { coverOf, loadSongs, pagedQueue, songsKey, useMusic, type SongsView } from "./songs"

export type MusicSearch = { tab?: "playlists" | "albums" | "artists" | "stats" }

const tabs = [
  ["songs", "Songs"],
  ["playlists", "Playlists"],
  ["albums", "Albums"],
  ["artists", "Artists"],
  ["stats", "Stats"],
] as const

type Tab = (typeof tabs)[number][0]

const VERDIGRIS = "var(--verdigris)"

const isSound = (f: File) => f.type.startsWith("audio/") || /\.(mp3|m4a|aac|flac|ogg|opus|wav)$/i.test(f.name)

export function MusicPage() {
  const { data } = useMusic()
  const { tab = "songs" } = useSearch({ from: "/app/music" })
  const navigate = useNavigate()
  const scroller = useKeptScroll()
  const upload = useUpload(data?.folder_id)
  const newPlaylist = useNewPlaylist()
  const filled = Boolean(data?.songs)
  const add: PageAct = {
    key: "music",
    label: "Upload music",
    icon: Upload,
    color: VERDIGRIS,
    run: () =>
      void pickFiles({ accept: "audio/*,.mp3,.m4a,.flac,.ogg,.opus" }).then((files) => upload(pickedFromInput(files.filter(isSound)))),
  }
  const playlist: PageAct = { key: "playlist", label: "New playlist", icon: ListMusic, color: VERDIGRIS, run: () => void newPlaylist() }
  return (
    <Page key={tab} scroller={scroller}>
      <PageHeader
        title="Music"
        tabs={{
          value: tab,
          options: tabs,
          onChange: (t: Tab) => void navigate({ to: "/music", search: t === "songs" ? {} : { tab: t } }),
        }}
        acts={tab === "playlists" ? [playlist, add] : [add, { ...playlist, placed: true }]}
      />
      {!data ? null : !filled ? (
        <Teach icon={Disc3} title="No music yet" act={add}>
          Upload your songs and Arza sorts them by artist and album. Songs you put in the Music folder of Files show here too.
        </Teach>
      ) : tab === "songs" ? (
        <Songs />
      ) : tab === "playlists" ? (
        <Playlists playlists={data.playlists} fresh={playlist} />
      ) : tab === "albums" ? (
        <>
          <AlbumTiles albums={data.albums} />
          {data.singles > 0 && <Singles count={data.singles} />}
        </>
      ) : tab === "artists" ? (
        <Artists artists={data.artists} />
      ) : (
        <MusicStats />
      )}
    </Page>
  )
}

function useSongs(view: SongsView) {
  const qc = useQueryClient()
  const queue = useMemo(() => pagedQueue(qc, view), [qc, view])
  return { ...usePaged(songsKey(view), (limit, offset) => loadSongs(view, limit, offset)), queue }
}

const sorts: { value: SongSort; label: string }[] = [
  { value: "artist", label: "Artist" },
  { value: "title", label: "Title" },
  { value: "newest", label: "Last added" },
  { value: "plays", label: "Most played" },
]
const order = stored("arza.music.sort", oneOf<SongSort>(["artist", "title", "newest", "plays"], "artist"))

function Songs() {
  const sort = order.use()
  const view = useMemo((): SongsView => (sort === "artist" ? {} : { sort }), [sort])
  const { total, more: seconds = 0, at, show, queue } = useSongs(view)
  if (total === undefined) return null
  return (
    <>
      <PageTools className="mb-3 max-md:mb-1" right={<SortBy value={sort} onChange={order.set} options={sorts} />}>
        <PlayBoth onPlay={() => void playQueue(queue)} onShuffle={() => void playQueue(queue, { shuffle: true })} />
        <span className="ml-1 truncate text-[13px] text-muted-foreground tabular-nums">
          {plural(total, "song")}
          <span className="max-md:hidden">, {inWords(seconds)}</span>
        </span>
      </PageTools>
      <SongRows key={sort} count={total} at={at} queue={queue} onRange={show} menu={(song) => <SongMenu song={song} />} />
    </>
  )
}

export function PlayBoth({ onPlay, onShuffle, disabled }: { onPlay: () => void; onShuffle?: () => void; disabled?: boolean }) {
  return (
    <>
      <Button className="rounded-full px-5" disabled={disabled} onClick={onPlay}>
        <Play className="size-4 fill-current" /> Play
      </Button>
      {onShuffle && (
        <Button variant="outline" className="rounded-full px-4" disabled={disabled} onClick={onShuffle}>
          <Shuffle className="size-4" /> Shuffle
        </Button>
      )}
    </>
  )
}

const tileText = 52

function MusicTiles({
  count,
  keyOf,
  onRange,
  children,
}: {
  count: number
  keyOf: (index: number) => string | number
  onRange?: (from: number, to: number) => void
  children: (index: number) => ReactNode
}) {
  const phone = useIsMobile()
  const sections = useMemo(() => [{ key: "all", count }], [count])
  const gap = phone ? 14 : 24
  return (
    <Tiles
      sections={sections}
      across={phone ? () => 2 : fitting(190, gap)}
      gap={gap}
      rowGap={phone ? 20 : 28}
      height={(width) => width + tileText}
      keyOf={keyOf}
      onRange={onRange}
    >
      {children}
    </Tiles>
  )
}

const named = "mt-2 block truncate font-serif text-[18px] leading-6 font-medium group-hover:underline"
const about = "block h-5 truncate text-[13px] leading-5 text-muted-foreground tabular-nums"

export function AlbumTiles({ albums, by = true }: { albums: MusicAlbum[]; by?: boolean }) {
  const qc = useQueryClient()
  return (
    <MusicTiles count={albums.length} keyOf={(i) => albums[i].id}>
      {(i) => {
        const a = albums[i]
        return (
          <Tile
            to={a.id}
            cover={<Cover src={coverOf(a)} name={a.title} />}
            title={a.title}
            sub={[by && a.artist, a.year, !by && plural(a.songs, "song")].filter(Boolean).join(" · ")}
            onPlay={() => void playQueue(pagedQueue(qc, { album_id: a.id }))}
          />
        )
      }}
    </MusicTiles>
  )
}

const singleSongs: SongsView = { singles: true }

function Singles({ count }: { count: number }) {
  const { total = count, at, show, queue } = useSongs(singleSongs)
  return (
    <Section title="Singles" note={plural(total, "song")}>
      <SongRows count={total} at={at} queue={queue} onRange={show} menu={(song) => <SongMenu song={song} />} />
    </Section>
  )
}

function Tile({ to, cover, title, sub, onPlay }: { to: string; cover: ReactNode; title: string; sub: string; onPlay: () => void }) {
  return (
    <div className="group relative">
      <Link to="/music/$id" params={{ id: to }} className="block">
        {cover}
        <span className={named}>{title}</span>
        <span className={about}>{sub}</span>
      </Link>
      <div className="pointer-events-none absolute inset-x-0 top-0 aspect-square">
        <button
          onClick={onPlay}
          aria-label={`Play ${title}`}
          title="Play"
          className="pointer-events-auto absolute right-2.5 bottom-2.5 flex size-11 items-center justify-center rounded-full bg-foreground text-background opacity-0 shadow-lg transition-opacity group-hover:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100"
        >
          <Play className="ml-0.5 size-4.5 fill-current" />
        </button>
      </div>
    </div>
  )
}

function Artists({ artists }: { artists: MusicArtist[] }) {
  return (
    <MusicTiles count={artists.length} keyOf={(i) => artists[i].id}>
      {(i) => {
        const a = artists[i]
        return (
          <Link to="/music/$id" params={{ id: a.id }} className="group block text-center">
            <Cover src={coverOf(a)} name={a.name} round />
            <span className={named}>{a.name}</span>
            <span className={about}>{[a.albums && plural(a.albums, "album"), plural(a.songs, "song")].filter(Boolean).join(" · ")}</span>
          </Link>
        )
      }}
    </MusicTiles>
  )
}

function Playlists({ playlists, fresh }: { playlists: MusicPlaylist[]; fresh: PageAct }) {
  const qc = useQueryClient()
  if (!playlists.length)
    return (
      <Teach icon={ListMusic} title="No playlists yet" act={fresh}>
        Put songs together for a moment: cooking, a long drive, falling asleep. Every song has “Add to a playlist” in its menu.
      </Teach>
    )
  return (
    <MusicTiles count={playlists.length} keyOf={(i) => playlists[i].id}>
      {(i) => {
        const p = playlists[i]
        return (
          <Tile
            to={p.id}
            cover={<PlaylistCover name={p.title} covers={p.covers} />}
            title={p.title}
            sub={plural(p.songs, "song")}
            onPlay={() => void playQueue(pagedQueue(qc, { playlist_id: p.id }))}
          />
        )
      }}
    </MusicTiles>
  )
}
