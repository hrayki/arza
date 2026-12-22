import { useMutation, useQueryClient } from "@tanstack/react-query"
import { ListPlus, Plus } from "lucide-react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { refresh } from "@/api/keys"
import type { Song } from "@/api/schema"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { useOpenEntity } from "@/lib/open-entity"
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

export function useCreatePlaylist() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (song: Song | undefined) => {
      const playlist = await unwrap(api.POST("/api/v1/entities", { body: { type: "playlist", title: "New playlist" } }))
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

export function AddToPlaylist({ song }: { song: Song }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          aria-label={`Add ${song.title} to a playlist`}
          title="Add to a playlist"
          className="rounded-[3px] p-1 text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent hover:text-foreground focus-visible:opacity-100 max-md:p-2.5 max-md:opacity-100"
        >
          <ListPlus className="size-3.5" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <Playlists song={song} />
      </DropdownMenuContent>
    </DropdownMenu>
  )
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
      <DropdownMenuLabel>Add to a playlist</DropdownMenuLabel>
      {data?.playlists.map((p) => (
        <DropdownMenuItem key={p.id} onSelect={() => add.mutate(p)}>
          <span className="max-w-64 truncate">{p.title}</span>
        </DropdownMenuItem>
      ))}
      {data && data.playlists.length > 0 && <DropdownMenuSeparator />}
      <DropdownMenuItem onSelect={() => create.mutate(song, { onSuccess: (p) => said(p.id, p.title) })}>
        <Plus className="size-3.5" />
        New playlist
      </DropdownMenuItem>
    </>
  )
}
