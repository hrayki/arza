import { keepPreviousData, useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query"
import { format } from "date-fns"
import { useEffect, useRef } from "react"
import { api, apiUrl, unwrap } from "@/api/client"
import { getItem, isOneOf, listAll } from "@/api/items"
import { keys, refresh } from "@/api/keys"
import type { Cover, EpisodeEntity, TitleEntity, TitleMetadata, TitleStatus } from "@/api/schema"
import { KINDS, kindInfo, MEDIA_KINDS, type MediaKind } from "./kinds"

export type { MediaKind }

export type LibraryItem = TitleEntity & { episodes_aired: number; episodes_watched: number }

export const STATUSES = KINDS.movie.statuses

export const statusesFor = (kind: MediaKind) => kindInfo(kind).statuses

const allStatuses = MEDIA_KINDS.flatMap((k) => KINDS[k].statuses)

export const statusLabel = (s: TitleStatus | undefined, kind?: MediaKind) =>
  (kind ? kindInfo(kind).statuses : allStatuses).find((x) => x.id === s)?.label ?? "No status"

const today = () => format(new Date(), "yyyy-MM-dd")

export function coverOf(item: { metadata: Pick<TitleMetadata, "poster" | "poster_url"> }, size: keyof Cover = "s"): string | undefined {
  const { poster, poster_url } = item.metadata
  return poster ? apiUrl("/media/{key}", { key: poster[size] }) : poster_url
}

export type EpisodeItem = EpisodeEntity & { season: number; number: number }

async function episodesOf(id: string): Promise<EpisodeItem[]> {
  const episodes = await listAll(["episode"], { parent_id: id })
  return episodes
    .map((e) => ({ ...e, season: e.properties.season ?? 0, number: e.properties.number ?? 0 }))
    .sort((a, b) => a.season - b.season || a.number - b.number)
}

export const isOut = ({ metadata }: EpisodeEntity) => !!metadata.aired && metadata.aired <= today()

function libraryList(kind: MediaKind) {
  return {
    queryKey: [...keys.library, "list", kind],
    queryFn: async (): Promise<LibraryItem[]> => {
      const [items, shows] = await Promise.all([listAll([kind]), kind === "show" ? unwrap(api.GET("/api/v1/media/progress")) : []])
      const counts = new Map(shows.map((s) => [s.id, s]))
      return items
        .map((it) => ({ ...it, episodes_aired: counts.get(it.id)?.aired ?? 0, episodes_watched: counts.get(it.id)?.watched ?? 0 }))
        .sort((a, b) => b.created_at.localeCompare(a.created_at))
    },
  }
}

export function useLibrary(kind: MediaKind) {
  return useQuery(libraryList(kind))
}

const combineLibraries = (results: { data?: LibraryItem[]; isLoading: boolean }[]) => ({
  data: results.flatMap((r) => r.data ?? []).sort((a, b) => b.created_at.localeCompare(a.created_at)),
  isLoading: results.some((r) => r.isLoading),
})

export function useLibraries(kinds: readonly MediaKind[]) {
  return useQueries({ queries: kinds.map(libraryList), combine: combineLibraries })
}

export function useShowEpisodes(id: string, enabled = true) {
  return useQuery({
    queryKey: [...keys.library, "episodes", id],
    queryFn: () => episodesOf(id),
    enabled,
  })
}

export function useRefreshPodcast(id: string) {
  const refresh = useRefreshLibrary()
  const asked = useRef(false)
  useEffect(() => {
    if (asked.current) return
    asked.current = true
    api.POST("/api/v1/podcasts/{id}/refresh", { params: { path: { id } } }).then(
      ({ data }) => {
        if (data && data.added > 0) refresh()
      },
      () => {},
    )
  }, [id, refresh])
}

export function useUpNext() {
  return useQuery({
    queryKey: [...keys.library, "up-next"],
    queryFn: () => unwrap(api.GET("/api/v1/media/up-next")),
  })
}

export function useRefreshMedia() {
  const refresh = useRefreshLibrary()
  return useMutation({
    mutationFn: (id: string) => unwrap(api.POST("/api/v1/media/{id}/refresh", { params: { path: { id } } })),
    onSuccess: refresh,
  })
}

export function useBookEditions(id: string, enabled: boolean) {
  return useQuery({
    queryKey: [...keys.library, "editions", id],
    enabled,
    queryFn: () => unwrap(api.GET("/api/v1/books/{id}/editions", { params: { path: { id } } })),
    staleTime: 5 * 60_000,
  })
}

export function useSetBookEdition() {
  const refresh = useRefreshLibrary()
  return useMutation({
    mutationFn: ({ id, editionId }: { id: string; editionId: string }) =>
      unwrap(api.POST("/api/v1/books/{id}/edition", { params: { path: { id } }, body: { edition_id: editionId } })),
    onSuccess: refresh,
  })
}

export function useCatalogSearch(q: string, kind: MediaKind) {
  return useQuery({
    queryKey: ["catalog", "search", kind, q],
    queryFn: () => unwrap(api.GET("/api/v1/catalog/search", { params: { query: { q, kind } } })),
    enabled: q.trim().length >= 2,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  })
}

function useRefreshLibrary() {
  const qc = useQueryClient()
  return () => {
    refresh(qc, "show", "episode")
    void qc.invalidateQueries({ queryKey: keys.entities })
  }
}

const setStatus = (id: string, status: TitleStatus) =>
  unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { properties: { status } } }))

async function settleShow(showId: string) {
  const [show, episodes] = await Promise.all([getItem(showId), episodesOf(showId)])
  if (show.type !== "show" && show.type !== "podcast") return
  const out = episodes.filter((e) => e.season > 0 && isOut(e))
  const want = out.length > 0 && out.every((e) => e.properties.done) ? "done" : "in_progress"
  if (show.properties.status !== want) await setStatus(showId, want)
}

async function markWatched(ids: string[], done: boolean) {
  const shows = new Set<string>()
  for (const id of ids) {
    const e = await getItem(id)
    if (e.type === "episode") {
      await unwrap(api.POST("/api/v1/episodes/{id}/done", { params: { path: { id } }, body: { done } }))
      if (e.parent_id) shows.add(e.parent_id)
    } else if (e.type === "podcast") {
      if (done && e.properties.status !== "in_progress" && e.properties.status !== "done") await setStatus(id, "in_progress")
    } else if (isOneOf(e, ["movie", "book", "game", "article"])) {
      if (done && e.properties.status !== "done" && e.properties.status !== "dropped") await setStatus(id, "done")
    }
  }
  for (const show of shows) await settleShow(show)
}

export function useLogViewings() {
  const refresh = useRefreshLibrary()
  return useMutation({
    mutationFn: ({ ids }: { ids: string[] }) => markWatched(ids, true),
    onSuccess: refresh,
  })
}

export function useRemoveViewing() {
  const refresh = useRefreshLibrary()
  return useMutation({
    mutationFn: (id: string) => markWatched([id], false),
    onSuccess: refresh,
  })
}

export function useAddTitle() {
  const refresh = useRefreshLibrary()
  return useMutation({
    mutationFn: async ({ kind, providerId }: { kind: MediaKind; providerId: string }) =>
      (await unwrap(api.POST("/api/v1/catalog/add", { body: { kind, provider_id: providerId } }))).entity,
    onSuccess: refresh,
  })
}
