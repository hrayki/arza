import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { MoreHorizontal, Plus } from "lucide-react"
import type { ReactNode } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { refresh } from "@/api/keys"
import type { Song } from "@/api/schema"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { askValue } from "@/components/confirm"
import { useOpenEntity } from "@/lib/open-entity"
import { playNext } from "./player"
import { allSongsKey, useMusic, type AllSongs } from "./songs"

type Change = (ids: string[]) => string[]

const without =
  (id: string): Change =>
  (ids) =>
    ids.filter((x) => x !== id)

const beside =
  (id: string, other: string, after: boolean): Change =>
  (ids) => {
    const rest = without(id)(ids)
    return rest.toSpliced(rest.indexOf(other) + (after ? 1 : 0), 0, id)
  }

const withLast =
  (id: string): Change =>
  (ids) => [...without(id)(ids), id]

async function changePlaylist(id: string, change: Change) {
  const { relations } = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))
  const before = relations
    .filter((r) => r.type === "in_playlist" && r.source_id === id)
    .sort((a, b) => (a.position ?? 0) - (b.position ?? 0))
    .map((r) => r.target_id)
  await unwrap(api.PUT("/api/v1/playlists/{id}/tracks", { params: { path: { id } }, body: { track_ids: change(before) } }))
}

const failed = (err: unknown) =>
  toast.error("Couldn't change the playlist", { description: err instanceof Error ? err.message : undefined })

function useCreatePlaylist() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ title, song }: { title: string; song?: Song }) => {
      const playlist = await unwrap(api.POST("/api/v1/entities", { body: { type: "playlist", title } }))
      if (song) await changePlaylist(playlist.id, withLast(song.id))
      return playlist
    },
    onError: failed,
    onSettled: () => refresh(qc, "playlist"),
  })
}

export function useArrange(playlist: string) {
  const qc = useQueryClient()
  const queryKey = allSongsKey({ playlist_id: playlist })
  const mutationKey = ["arrange", playlist]
  const { mutate } = useMutation({
    mutationKey,
    scope: { id: `arrange ${playlist}` },
    mutationFn: (change: Change) => changePlaylist(playlist, change),
    onError: failed,
    onSettled: () => {
      if (qc.isMutating({ mutationKey }) === 1) refresh(qc, "playlist")
    },
  })
  const change = (next: Change, song: Song) => {
    void qc.cancelQueries({ queryKey })
    qc.setQueryData<AllSongs>(queryKey, (was) => {
      if (!was) return was
      const known = new Map([...was.songs, song].map((s) => [s.id, s]))
      const songs = next(was.songs.map((s) => s.id)).flatMap((id) => known.get(id) ?? [])
      return { songs, seconds: songs.reduce((n, s) => n + s.duration, 0) }
    })
    mutate(next)
  }
  return {
    move: (song: Song, other: Song, after: boolean) => change(beside(song.id, other.id, after), song),
    takeOut: (song: Song, next?: Song) => {
      change(without(song.id), song)
      toast(`Took “${song.title}” out of the playlist`, {
        action: { label: "Undo", onClick: () => change(next ? beside(song.id, next.id, false) : withLast(song.id), song) },
      })
    },
  }
}

export function SongMenu({ song, home, children }: { song: Song; home?: string; children?: ReactNode }) {
  const goes = [
    { id: song.album_id, says: "Go to the album" },
    { id: song.artist_id, says: "Go to the artist" },
  ]
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          aria-label={`More for ${song.title}`}
          title="More"
          className="flex size-8 items-center justify-center rounded-md text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent hover:text-foreground focus-visible:opacity-100 data-[state=open]:opacity-100 max-md:size-11 max-md:opacity-100"
        >
          <MoreHorizontal className="size-4" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuItem
          onSelect={() => {
            playNext(song)
            toast.success(`“${song.title}” plays next`)
          }}
        >
          Play next
        </DropdownMenuItem>
        <DropdownMenuSub>
          <DropdownMenuSubTrigger>Add to a playlist</DropdownMenuSubTrigger>
          <DropdownMenuSubContent className="max-h-80 overflow-y-auto">
            <Playlists song={song} />
          </DropdownMenuSubContent>
        </DropdownMenuSub>
        {goes.map(
          ({ id, says }) =>
            id &&
            id !== home && (
              <DropdownMenuItem key={says} asChild>
                <Link to="/music/$id" params={{ id }}>
                  {says}
                </Link>
              </DropdownMenuItem>
            ),
        )}
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function useNewPlaylist() {
  const create = useCreatePlaylist()
  const navigate = useNavigate()
  return async () => {
    const title = (await askValue("New playlist", { label: "Name", action: "Create" }))?.trim()
    if (title) create.mutate({ title }, { onSuccess: ({ id }) => void navigate({ to: "/music/$id", params: { id } }) })
  }
}

function Playlists({ song }: { song: Song }) {
  const qc = useQueryClient()
  const openEntity = useOpenEntity()
  const { data } = useMusic()
  const create = useCreatePlaylist()
  const said = (id: string, title: string) =>
    toast.success(`Added to ${title}`, { action: { label: "Open", onClick: () => void openEntity(id) } })
  const add = useMutation({
    mutationFn: ({ id }: { id: string; title: string }) => changePlaylist(id, (ids) => (ids.includes(song.id) ? ids : [...ids, song.id])),
    onSuccess: (_, { id, title }) => {
      refresh(qc, "playlist")
      said(id, title)
    },
    onError: failed,
  })
  return (
    <>
      {data?.playlists.map((p) => (
        <DropdownMenuItem key={p.id} onSelect={() => add.mutate(p)}>
          <span className="max-w-64 truncate">{p.title}</span>
        </DropdownMenuItem>
      ))}
      {data && data.playlists.length > 0 && <DropdownMenuSeparator />}
      <DropdownMenuItem
        onSelect={async () => {
          const title = (await askValue("New playlist", { label: "Name", action: "Create" }))?.trim()
          const made = title && (await create.mutateAsync({ title, song }).catch(() => undefined))
          if (made) said(made.id, made.title)
        }}
      >
        <Plus className="size-3.5" />
        New playlist
      </DropdownMenuItem>
    </>
  )
}
