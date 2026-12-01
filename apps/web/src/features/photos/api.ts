import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, unwrap } from "@/api/client"
import { fileUrl } from "@/features/files/api"

export type Photo = {
  id: string
  title: string
  kind: string
  taken_at: string
  width?: number
  height?: number
  duration?: number
  album?: string
  favourite?: boolean
  thumb: boolean
  version?: string
}

type PhotoDuplicateGroup = {
  reason: string
  photos: Photo[]
}

const photosKey = ["photos"] as const

export type PhotoView = { album?: string; loose?: boolean; favourite?: boolean; year?: number }

type RawPhoto = {
  id: string
  title: string
  kind: string
  taken_at: string
  width?: number
  height?: number
  duration?: number
  album_id?: string
  favourite?: boolean
  thumb: boolean
  version?: string
}

function toPhoto(r: RawPhoto): Photo {
  return {
    id: r.id,
    title: r.title,
    kind: r.kind,
    taken_at: r.taken_at,
    width: r.width,
    height: r.height,
    duration: r.duration,
    album: r.album_id,
    favourite: Boolean(r.favourite),
    thumb: r.thumb,
    version: r.version,
  }
}

export const usePhotos = (view: PhotoView) =>
  useInfiniteQuery({
    queryKey: [...photosKey, "list", view.album ?? "", !!view.loose, !!view.favourite, view.year ?? 0],
    queryFn: async ({ pageParam }) => {
      const res = await unwrap(
        api.GET("/api/v1/photos", {
          params: {
            query: {
              album_id: view.album || undefined,
              loose: view.loose || undefined,
              favourite: view.favourite || undefined,
              year: view.year || undefined,
              cursor: pageParam || undefined,
              limit: 120,
            },
          },
        }),
      )
      return {
        folder: res.root_id,
        items: (res.photos ?? []).map(toPhoto),
        albums: (res.albums ?? []).map((a) => ({
          id: a.id,
          title: a.title,
          parent_id: a.parent_id,
          count: a.count,
          cover_id: a.cover_id,
          cover_version: a.cover_version,
        })),
        years: res.years ?? [],
        total: res.total,
        next: res.next_cursor || undefined,
      }
    },
    initialPageParam: "",
    getNextPageParam: (last) => last.next,
  })

export const usePhotosMeta = () =>
  useQuery({
    queryKey: [...photosKey, "meta"],
    queryFn: async () => {
      const res = await unwrap(api.GET("/api/v1/photos", { params: { query: { limit: 1 } } }))
      return {
        folder: res.root_id,
        albums: (res.albums ?? []).map((a) => ({
          id: a.id,
          title: a.title,
          parent_id: a.parent_id,
          count: a.count,
          cover_id: a.cover_id,
          cover_version: a.cover_version,
        })),
        years: res.years ?? [],
        total: res.total,
      }
    },
    staleTime: 30_000,
  })

export const useOnThisDay = () =>
  useQuery({
    queryKey: [...photosKey, "on-this-day"],
    queryFn: async () => {
      const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
      const items = ((await unwrap(api.GET("/api/v1/photos/on-this-day", { params: { query: { tz } } }))) ?? []).map(toPhoto)
      const nowYear = new Date().getFullYear()
      const out: { year: number; years_ago: number; photos: Photo[] }[] = []
      for (const p of items) {
        const year = new Date(p.taken_at).getFullYear()
        if (out.at(-1)?.year !== year) out.push({ year, years_ago: nowYear - year, photos: [] })
        const m = out.at(-1)!
        if (m.photos.length < 24) m.photos.push(p)
      }
      return out
    },
    staleTime: 60_000,
  })

export const usePhotoDuplicates = (enabled: boolean) =>
  useQuery({
    queryKey: [...photosKey, "duplicates"],
    enabled,
    queryFn: async (): Promise<PhotoDuplicateGroup[]> => {
      const groups = (await unwrap(api.GET("/api/v1/photos/duplicates"))) ?? []
      return groups.map((g) => ({
        reason: g.reason,
        photos: (g.photos ?? []).map(toPhoto),
      }))
    },
  })

export const useAlbums = (parent?: string) => {
  const meta = usePhotosMeta()
  const root = meta.data?.folder
  const target = parent ?? root
  const albums = (meta.data?.albums ?? []).filter((a) => (a.parent_id ?? root) === target)
  return {
    ...meta,
    data: meta.data ? { folder: root, albums, allAlbums: meta.data.albums } : undefined,
  }
}

const withVersion = (url: string, version?: string) =>
  version ? `${url}${url.includes("?") ? "&" : "?"}v=${encodeURIComponent(version)}` : url

export const thumbUrl = (p: Pick<Photo, "id" | "version">) => withVersion(fileUrl(p.id, "thumb"), p.version)
export const previewUrl = (p: Pick<Photo, "id" | "version">) => withVersion(fileUrl(p.id, "preview"), p.version)
export const contentUrl = (p: Pick<Photo, "id" | "version">) => withVersion(fileUrl(p.id, "content"), p.version)

export function useNewAlbum() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ title, parent }: { title: string; parent: string }) =>
      unwrap(api.POST("/api/v1/entities", { body: { type: "file_folder", title, parent_id: parent } })),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: photosKey })
      qc.invalidateQueries({ queryKey: ["file-folders"] })
    },
  })
}

export function useMovePhotos() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ ids, to }: { ids: string[]; to: string }) => {
      for (const id of ids) await unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { move_to: to } }))
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: photosKey })
      qc.invalidateQueries({ queryKey: ["file-folders"] })
    },
  })
}

export function useTogglePhotoFavourite() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, favourite }: { id: string; favourite: boolean }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { properties: { favourite } } })),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: photosKey })
    },
  })
}

export function useRotatePhoto() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, degrees }: { id: string; degrees: number }) =>
      unwrap(api.POST("/api/v1/photos/{id}/rotate", { params: { path: { id } }, body: { degrees } })),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: photosKey })
      qc.invalidateQueries({ queryKey: ["entity"] })
    },
  })
}
