import { queryOptions, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { asFileItem, fileUrl, listAll } from "@/features/files/api"

export type Photo = {
  id: string
  title: string
  kind: string
  taken_at: string
  width?: number
  height?: number
  duration?: number
  album?: string
}

type Row = Photo & { parent: string; at: number; thumb: boolean }
type Library = { root?: string; folders: EntitySummary[]; photos: Row[] }

export const photosKey = ["photos"] as const

/** Which photos: all, an album (at any depth), or loose: the ones directly in Photos (or the album), in no album. */
export type PhotoView = { album?: string; loose?: boolean; to?: string }

const num = (v: unknown) => (typeof v === "number" ? v : undefined)

function asPhoto(e: EntitySummary, root: string): Row {
  const md = e.metadata ?? {}
  const at = typeof md.taken_at === "string" ? Date.parse(md.taken_at) : Date.parse(asFileItem(e).created_at)
  return {
    id: e.id,
    title: e.title,
    kind: String(md.kind ?? ""),
    taken_at: new Date(at).toISOString(),
    width: num(md.width),
    height: num(md.height),
    duration: num(md.duration),
    album: e.parent_id && e.parent_id !== root ? e.parent_id : undefined,
    parent: e.parent_id ?? "",
    at,
    thumb: typeof md.thumb === "string",
  }
}

function inside(folders: EntitySummary[], from: string) {
  const out = new Set([from])
  for (let grew = true; grew;) {
    grew = false
    for (const f of folders)
      if (f.parent_id && out.has(f.parent_id) && !out.has(f.id)) {
        out.add(f.id)
        grew = true
      }
  }
  return out
}

const libraryQuery = queryOptions({
  queryKey: [...photosKey, "library"],
  queryFn: async (): Promise<Library> => {
    const all = await listAll({ type: "file_folder" })
    const root = all.find((f) => f.builtin === "photos")?.id
    if (!root) return { folders: [], photos: [] }
    const tree = inside(all, root)
    const files = (await Promise.all([...tree].map((parent_id) => listAll({ type: "file", parent_id })))).flat()
    const photos = files
      .filter((f) => f.metadata?.kind === "image" || f.metadata?.kind === "video")
      .map((f) => asPhoto(f, root))
      .sort((a, b) => b.at - a.at || b.id.localeCompare(a.id))
    return { root, folders: all.filter((f) => f.id !== root && tree.has(f.id)), photos }
  },
  staleTime: 60_000,
})

function pick(lib: Library, view: Omit<PhotoView, "to">) {
  if (!lib.root) return []
  const from = view.album ?? lib.root
  if (view.loose) return lib.photos.filter((p) => p.parent === from)
  const tree = inside(lib.folders, from)
  return lib.photos.filter((p) => tree.has(p.parent))
}

export const usePhotos = (view: PhotoView) => {
  const qc = useQueryClient()
  return useInfiniteQuery({
    queryKey: [...photosKey, "list", view.album ?? "", !!view.loose, view.to ?? ""],
    queryFn: async ({ pageParam }) => {
      const lib = await qc.fetchQuery(libraryQuery)
      const to = view.to ? Date.parse(view.to) : Infinity
      const all = pick(lib, view).filter((p) => p.at < to)
      const next = pageParam + 200
      return { folder: lib.root, items: all.slice(pageParam, next), next: next < all.length ? next : undefined }
    },
    initialPageParam: 0,
    getNextPageParam: (last) => last.next,
  })
}

export const usePhotoYears = (view: PhotoView) =>
  useQuery({
    ...libraryQuery,
    select: (lib) => {
      const years = new Map<number, number>()
      for (const p of pick(lib, view)) {
        const y = new Date(p.at).getFullYear()
        years.set(y, (years.get(y) ?? 0) + 1)
      }
      return [...years].map(([year, count]) => ({ year, count })).sort((a, b) => b.year - a.year)
    },
  })

export const useOnThisDay = () =>
  useQuery({
    ...libraryQuery,
    select: (lib) => {
      const now = new Date()
      const out: { year: number; years_ago: number; photos: Photo[] }[] = []
      const day = lib.photos
        .filter((p) => {
          const d = new Date(p.at)
          return d.getMonth() === now.getMonth() && d.getDate() === now.getDate() && d.getFullYear() < now.getFullYear()
        })
        .slice(0, 300)
      for (const p of day) {
        const year = new Date(p.at).getFullYear()
        if (out.at(-1)?.year !== year) out.push({ year, years_ago: now.getFullYear() - year, photos: [] })
        const m = out.at(-1)!
        if (m.photos.length < 24) m.photos.push(p)
      }
      return out
    },
  })

export const useAlbums = (parent?: string) =>
  useQuery({
    ...libraryQuery,
    select: (lib) => {
      const from = parent ?? lib.root
      const albums = lib.folders
        .filter((f) => f.parent_id === from)
        .map((f) => {
          const photos = pick(lib, { album: f.id })
          return {
            id: f.id,
            title: f.title,
            count: photos.length,
            covers: photos
              .filter((p) => p.thumb)
              .slice(0, 4)
              .map((p) => p.id),
            latest: photos[0]?.at ?? -Infinity,
          }
        })
        .sort((a, b) => b.latest - a.latest)
      return { folder: lib.root, albums }
    },
  })

export const thumbUrl = (p: Pick<Photo, "id">) => fileUrl(p.id, "thumb")
export const previewUrl = (p: Pick<Photo, "id">) => fileUrl(p.id, "preview")

/** Makes a new album: a folder inside Photos, or inside an album. */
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

/** Moves photos into an album, or back into Photos itself (no album). */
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
