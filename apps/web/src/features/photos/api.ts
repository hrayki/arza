import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query"
import { useCallback, useMemo } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { restoreDeleted } from "@/api/hooks"
import { keepItem, keys, refresh } from "@/api/keys"
import type { PhotoItem } from "@/api/schema"
import { useOwnersZone } from "@/lib/settings"
import { deviceZone, wallTime } from "@/lib/zone"

export type PhotoView = { album_id?: string; loose?: boolean; favourite?: boolean }

export function useTakenAt() {
  const zone = useOwnersZone()
  return useCallback((photo: Pick<PhotoItem, "taken_at">) => wallTime(zone, photo.taken_at), [zone])
}

export const dayTaken = (takenAt: string) => takenAt.slice(0, 10)

export const usePhotoMonths = (view: PhotoView) =>
  useQuery({
    queryKey: [...keys.photos, "months", view],
    queryFn: () => unwrap(api.GET("/api/v1/photos/months", { params: { query: view } })),
  })

const latest = (answers: { data?: PhotoItem[] }[]) => answers.map((a) => a.data)

export function useMonthsOfPhotos(view: PhotoView, asked: string[], wanted: Set<string>) {
  const photos = useQueries({
    combine: latest,
    queries: asked.map((month) => ({
      queryKey: [...keys.photos, "month", view, month],
      enabled: wanted.has(month),
      queryFn: () => unwrap(api.GET("/api/v1/photos/months/{month}", { params: { path: { month }, query: view } })),
    })),
  })
  return useMemo(() => {
    const months = new Map<string, PhotoItem[]>()
    asked.forEach((month, i) => {
      const its = photos[i]
      if (its) months.set(month, its)
    })
    return months
  }, [asked, photos])
}

export const usePhotosMeta = () =>
  useQuery({
    queryKey: [...keys.photos, "meta"],
    queryFn: () => unwrap(api.GET("/api/v1/photos", { params: { query: { limit: 1 } } })),
    staleTime: 30_000,
  })

export const useLoosePhotos = (enabled: boolean) =>
  useQuery({
    queryKey: [...keys.photos, "loose"],
    enabled,
    queryFn: () => unwrap(api.GET("/api/v1/photos", { params: { query: { loose: true, limit: 1 } } })),
  })

export function byYear(photos: PhotoItem[], takenAt: (photo: PhotoItem) => string) {
  const years: { year: number; photos: PhotoItem[] }[] = []
  for (const photo of photos) {
    const year = Number(takenAt(photo).slice(0, 4))
    if (years.at(-1)?.year !== year) years.push({ year, photos: [] })
    years.at(-1)?.photos.push(photo)
  }
  return years
}

const mostOfAYear = 24

export function useOnThisDay() {
  const takenAt = useTakenAt()
  return useQuery({
    queryKey: [...keys.photos, "on-this-day"],
    queryFn: () => unwrap(api.GET("/api/v1/photos/on-this-day", { params: { query: { tz: deviceZone() } } })),
    select: useCallback(
      (photos: PhotoItem[]) => byYear(photos, takenAt).map(({ year, photos }) => ({ year, photos: photos.slice(0, mostOfAYear) })),
      [takenAt],
    ),
    staleTime: 60_000,
  })
}

export const usePhotoDuplicates = (enabled: boolean) =>
  useQuery({
    queryKey: [...keys.photos, "duplicates"],
    enabled,
    queryFn: () => unwrap(api.GET("/api/v1/photos/duplicates")),
  })

export const useAlbums = (parent?: string) => {
  const meta = usePhotosMeta()
  const root = meta.data?.root_id
  const target = parent ?? root
  const albums = (meta.data?.albums ?? []).filter((a) => (a.parent_id ?? root) === target)
  return {
    ...meta,
    data: meta.data ? { root_id: meta.data.root_id, albums } : undefined,
  }
}

export function useNewAlbum() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ title, parent }: { title: string; parent: string }) =>
      unwrap(api.POST("/api/v1/entities", { body: { type: "file_folder", title, parent_id: parent } })),
    onSuccess: () => refresh(qc, "file_folder"),
  })
}

export function useTrashPhotos() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (photos: PhotoItem[]) => {
      for (const { id } of photos) await unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id } } }))
      return photos
    },
    onSuccess: (photos) =>
      void toast(photos.length === 1 ? `Deleted “${photos[0].title}”` : `Deleted ${photos.length} photos`, {
        duration: 15_000,
        action: {
          label: "Undo",
          onClick: async () => {
            for (const { id } of photos) await restoreDeleted(qc, { id, type: "file" })
          },
        },
      }),
    onSettled: () => refresh(qc, "file"),
  })
}

export function useMovePhotos() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ ids, to }: { ids: string[]; to: string }) => {
      for (const id of ids) await unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { move_to: to } }))
    },
    onSettled: () => refresh(qc, "file"),
  })
}

export function useFavouritePhotos() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ ids, favourite }: { ids: string[]; favourite: boolean }) => {
      for (const id of ids)
        await unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { properties: { favourite } } }))
    },
    onSettled: () => refresh(qc, "file"),
  })
}

export function useTogglePhotoFavourite() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, favourite }: { id: string; favourite: boolean }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { properties: { favourite } } })),
    onSuccess: (photo) => {
      keepItem(qc, photo)
      refresh(qc, "file")
    },
  })
}

export function useRotatePhoto() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, degrees }: { id: string; degrees: number }) =>
      unwrap(api.POST("/api/v1/photos/{id}/rotate", { params: { path: { id } }, body: { degrees } })),
    onSuccess: () => {
      refresh(qc, "file")
      void qc.invalidateQueries({ queryKey: keys.entities })
    },
  })
}
