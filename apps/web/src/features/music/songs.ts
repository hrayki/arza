import { useQuery, type QueryClient } from "@tanstack/react-query"
import { api, apiUrl, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import type { MusicCover, Song, SongSort } from "@/api/schema"
import { thumbUrl } from "@/features/files/api"
import { pageSize, type Page } from "@/lib/paged"

export type Upcoming = { size: () => Promise<number>; at: (index: number) => Promise<Song | undefined> }

export type Queue = () => Upcoming

export type SongsView = { album_id?: string; artist_id?: string; playlist_id?: string; singles?: boolean; ids?: string[]; sort?: SongSort }

const most = 500

const read = (view: SongsView, limit: number, offset: number) =>
  unwrap(api.GET("/api/v1/music/songs", { params: { query: { ...view, limit, offset } } }))

export const songsKey = (view: SongsView) => [...keys.songs, view]
export const allSongsKey = (view: SongsView) => [...songsKey(view), "all"]

export async function loadSongs(view: SongsView, limit: number, offset: number): Promise<Page<Song, number>> {
  const { songs, total, seconds } = await read(view, limit, offset)
  return { rows: songs, total, more: seconds }
}

export type AllSongs = { songs: Song[]; seconds: number }

export function useAllSongs(view: SongsView, enabled = true) {
  return useQuery({
    queryKey: allSongsKey(view),
    enabled,
    queryFn: async (): Promise<AllSongs> => {
      const { songs, total, seconds } = await read(view, most, 0)
      const further = Array.from({ length: Math.ceil(total / most) - 1 }, (_, i) => read(view, most, (i + 1) * most))
      return { songs: [...songs, ...(await Promise.all(further)).flatMap((p) => p.songs)], seconds }
    },
  })
}

export const useMusic = (enabled = true) =>
  useQuery({ queryKey: keys.musicLibrary, enabled, queryFn: () => unwrap(api.GET("/api/v1/music")) })

export function pagedQueue(qc: QueryClient, view: SongsView): Queue {
  return () => {
    const taken = new Map<number, Page<Song, number>>()
    const page = async (n: number) => {
      const known = taken.get(n)
      if (known) return known
      const songs = await qc.fetchQuery({
        queryKey: [...songsKey(view), n],
        queryFn: () => loadSongs(view, pageSize, n * pageSize),
        staleTime: 5 * 60_000,
      })
      taken.set(n, songs)
      return songs
    }
    return {
      size: async () => (await page(0)).total,
      at: async (index) => (await page(Math.floor(index / pageSize))).rows[index % pageSize],
    }
  }
}

export const queueOf =
  (songs: Song[]): Queue =>
  () => ({ size: async () => songs.length, at: async (index) => songs[index] })

export const coverOf = ({ poster, poster_url, picture }: MusicCover) =>
  poster
    ? apiUrl("/media/{key}", { key: poster.s })
    : (poster_url ?? (picture && thumbUrl({ id: picture.file_id, version: picture.version })))

export const songCover = ({ poster, poster_url, thumb, file_id, version }: Song) =>
  coverOf({ poster, poster_url, picture: thumb ? { file_id, version } : undefined })
