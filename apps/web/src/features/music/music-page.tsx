import { useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { Disc3, Play, Plus, Shuffle, Upload } from "lucide-react"
import { useMemo, useRef, type ReactNode } from "react"
import type { MusicAlbum, MusicArtist, MusicLibrary, MusicPlaylist } from "@/api/schema"
import { Page, PageHeader, PageTools, Section } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { fitting, Tiles } from "@/components/virtual"
import { pickedFromInput } from "@/features/files/api"
import { useUpload } from "@/features/files/uploads"
import { usePaged } from "@/lib/paged"
import { useMedia } from "@/lib/use-mobile"
import { cn, plural } from "@/lib/utils"
import { Cover, PlaylistCover } from "./covers"
import { MusicStats } from "./music-stats"
import { playQueue } from "./player"
import { AddToPlaylist, useCreatePlaylist } from "./playlists"
import { SongRows } from "./song-rows"
import { coverOf, loadSongs, pagedQueue, songCover, songsKey, useMusic, type SongsView } from "./songs"

export type MusicSearch = { tab?: "playlists" | "albums" | "artists" | "stats" }

const tabs = [
  ["songs", "Songs"],
  ["playlists", "Playlists"],
  ["albums", "Albums"],
  ["artists", "Artists"],
  ["stats", "Stats"],
] as const

type Tab = (typeof tabs)[number][0]

const everySong: SongsView = {}
const singleSongs: SongsView = { singles: true }

export function MusicPage() {
  const { data } = useMusic()
  const qc = useQueryClient()
  const search = useSearch({ from: "/app/music" })
  const navigate = useNavigate()
  const tab: Tab = search.tab ?? "songs"
  const filled = Boolean(data?.songs)
  return (
    <Page>
      <PageHeader
        title="Music"
        tabs={
          filled
            ? { value: tab, options: tabs, onChange: (t) => navigate({ to: "/music", search: t === "songs" ? {} : { tab: t } }) }
            : undefined
        }
        actions={
          filled && (
            <>
              <Button
                size="sm"
                variant="outline"
                className="h-8"
                aria-label="Shuffle all"
                title="Shuffle all"
                onClick={() => void playQueue(pagedQueue(qc, everySong), { shuffle: true })}
              >
                <Shuffle className="size-3.5" /> <span className="max-sm:hidden">Shuffle all</span>
              </Button>
              {data && <UploadMusic folder={data.folder_id} />}
            </>
          )
        }
      />
      {data && !filled ? (
        <Teach icon={Disc3} title="No music yet" actions={<UploadMusic folder={data.folder_id} quiet />}>
          Upload your songs and Arza sorts them by artist and album. Songs added in Files show here when they're in the Music folder. They
          count toward your storage.
        </Teach>
      ) : (
        <>
          <PageTools className="max-sm:hidden">
            <span className="text-sm text-muted-foreground tabular-nums">{data && summary(data, tab)}</span>
          </PageTools>
          {tab === "songs" && <Songs />}
          {tab === "playlists" && data && <Playlists playlists={data.playlists} />}
          {tab === "albums" && data && (
            <>
              <AlbumTiles albums={data.albums} />
              {data.singles > 0 && <Singles count={data.singles} alone={data.albums.length === 0} />}
            </>
          )}
          {tab === "artists" && data && <Artists artists={data.artists} />}
          {tab === "stats" && <MusicStats />}
        </>
      )}
    </Page>
  )
}

function summary({ songs, singles, albums, artists, playlists }: MusicLibrary, tab: Tab) {
  switch (tab) {
    case "songs":
      return plural(songs, "song")
    case "playlists":
      return playlists.length ? plural(playlists.length, "playlist") : "No playlists yet"
    case "albums":
      return [albums.length && plural(albums.length, "album"), singles && plural(singles, "single")].filter(Boolean).join(" · ")
    case "artists":
      return plural(artists.length, "artist")
    case "stats":
      return "Listening history"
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

function useSongs(view: SongsView) {
  const qc = useQueryClient()
  const queue = useMemo(() => pagedQueue(qc, view), [qc, view])
  return { ...usePaged(songsKey(view), (limit, offset) => loadSongs(view, limit, offset)), queue }
}

function Songs() {
  const { total = 0, at, show, queue } = useSongs(everySong)
  return <SongRows count={total} at={at} queue={queue} onRange={show} actions={(song) => <AddToPlaylist song={song} />} />
}

const tileText = 44

function MusicTiles({
  count,
  narrowest = 160,
  keyOf,
  onRange,
  children,
}: {
  count: number
  narrowest?: number
  keyOf: (index: number) => string | number
  onRange?: (from: number, to: number) => void
  children: (index: number) => ReactNode
}) {
  const phone = useMedia("(max-width: 639px)")
  const sections = useMemo(() => [{ key: "all", count }], [count])
  const gap = phone ? 12 : 20
  return (
    <Tiles
      sections={sections}
      across={phone ? () => 2 : fitting(narrowest, gap)}
      gap={gap}
      rowGap={28}
      height={(width) => width + tileText}
      keyOf={keyOf}
      onRange={onRange}
    >
      {children}
    </Tiles>
  )
}

export function AlbumTiles({ albums }: { albums: MusicAlbum[] }) {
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
            sub={[a.artist, a.year].filter(Boolean).join(" · ")}
            onPlay={() => void playQueue(pagedQueue(qc, { album_id: a.id }))}
          />
        )
      }}
    </MusicTiles>
  )
}

function Singles({ count, alone }: { count: number; alone: boolean }) {
  const { total = count, at, show, queue } = useSongs(singleSongs)
  return (
    <Section title="Singles" className={cn(alone && "mt-0")}>
      <MusicTiles count={total} keyOf={(i) => at(i)?.id ?? i} onRange={show}>
        {(i) => {
          const song = at(i)
          if (!song) return <div className="aspect-square rounded-xl bg-muted" />
          return (
            <Tile
              to={song.id}
              cover={<Cover src={songCover(song)} name={song.title} />}
              title={song.title}
              sub={song.artist ?? ""}
              onPlay={() => void playQueue(queue, { from: i, song })}
            />
          )
        }}
      </MusicTiles>
    </Section>
  )
}

function Tile({ to, cover, title, sub, onPlay }: { to: string; cover: ReactNode; title: string; sub: string; onPlay: () => void }) {
  return (
    <div className="group relative">
      <Link to="/music/$id" params={{ id: to }} className="block">
        {cover}
        <div className="mt-2 h-5 truncate text-sm font-medium">{title}</div>
        <div className="h-4 truncate text-xs text-muted-foreground">{sub}</div>
      </Link>
      <div className="pointer-events-none absolute inset-x-0 top-0 aspect-square">
        <button
          onClick={onPlay}
          aria-label={`Play ${title}`}
          className="pointer-events-auto absolute right-2 bottom-2 flex size-10 items-center justify-center rounded-full bg-foreground text-background opacity-0 shadow-lg transition-opacity group-hover:opacity-100 focus-visible:opacity-100 max-md:opacity-100"
        >
          <Play className="ml-0.5 size-4 fill-current" />
        </button>
      </div>
    </div>
  )
}

function Artists({ artists }: { artists: MusicArtist[] }) {
  return (
    <MusicTiles count={artists.length} narrowest={150} keyOf={(i) => artists[i].id}>
      {(i) => {
        const a = artists[i]
        return (
          <Link to="/music/$id" params={{ id: a.id }} className="block text-center">
            <Cover src={coverOf(a)} name={a.name} round />
            <div className="mt-2 h-5 truncate text-sm font-medium">{a.name}</div>
            <div className="h-4 truncate text-xs text-muted-foreground">
              {[a.albums && plural(a.albums, "album"), plural(a.songs, "song")].filter(Boolean).join(" · ")}
            </div>
          </Link>
        )
      }}
    </MusicTiles>
  )
}

function Playlists({ playlists }: { playlists: MusicPlaylist[] }) {
  const navigate = useNavigate()
  const create = useCreatePlaylist()
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(160px,1fr))] gap-x-5 gap-y-7 max-sm:grid-cols-2 max-sm:gap-x-3">
      {playlists.map((p) => (
        <Link key={p.id} to="/music/$id" params={{ id: p.id }} className="min-w-0">
          <PlaylistCover name={p.title} />
          <div className="mt-2 truncate text-sm font-medium">{p.title}</div>
          <div className="truncate text-xs text-muted-foreground">{plural(p.songs, "song")}</div>
        </Link>
      ))}
      <button
        onClick={() => create.mutate(undefined, { onSuccess: ({ id }) => void navigate({ to: "/music/$id", params: { id } }) })}
        disabled={create.isPending}
        className="flex aspect-square flex-col items-center justify-center gap-2 rounded-xl border border-dashed text-sm text-muted-foreground hover:bg-accent hover:text-foreground"
      >
        <Plus className="size-5" /> New playlist
      </button>
    </div>
  )
}
