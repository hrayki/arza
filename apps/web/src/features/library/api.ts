import { keepPreviousData, useMutation, useQueries, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"
import { format } from "date-fns"
import { useEffect, useRef } from "react"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { KINDS, kindInfo, MEDIA_KINDS, type MediaKind } from "./kinds"

export type { MediaKind }

export type LibraryItem = EntitySummary & { created_at: string; episodes_aired: number; episodes_watched: number }
export type EpisodeItem = EntitySummary & { season: number; number: number }
export type UpNextSeries = { id: string; title: string; position: number; label?: string; done: number; total: number }
export type UpNextEntry = {
  item: EntitySummary
  next_episode?: EntitySummary
  watched: number
  total: number
  remaining: number
  aired?: string
  series?: UpNextSeries
}

export const STATUSES = KINDS.movie.statuses

export const statusesFor = (kind: string) => kindInfo(kind).statuses

const allStatuses = MEDIA_KINDS.flatMap((k) => KINDS[k].statuses)

export const statusLabel = (s: unknown, kind?: string) =>
  (kind ? kindInfo(kind).statuses : allStatuses).find((x) => x.id === s)?.label ?? "No status"

export const today = () => format(new Date(), "yyyy-MM-dd")

export const libraryKeys = {
  all: ["library"] as const,
  list: (kind: MediaKind) => ["library", "list", kind] as const,
  episodes: (id: string) => ["library", "episodes", id] as const,
  allEpisodes: ["library", "episodes"] as const,
  upNext: ["library", "up-next"] as const,
}

const page = 500

export async function listAll(type: string, query: { parent_id?: string } = {}) {
  const out: EntitySummary[] = []
  for (let offset = 0; ; offset += page) {
    const got = (await unwrap(api.GET("/api/v1/entities", { params: { query: { type, limit: page, offset, ...query } } }))) ?? []
    out.push(...got)
    if (got.length < page) return out
  }
}

function createdAt(id: string) {
  const ms = parseInt(id.replace(/-/g, "").slice(0, 12), 16)
  return Number.isFinite(ms) ? new Date(ms).toISOString() : ""
}

const prop = (e: { properties?: unknown }, key: string) => ((e.properties ?? {}) as Record<string, unknown>)[key]

const aired = (e: { metadata?: unknown }, on: string) => {
  const a = ((e.metadata ?? {}) as Record<string, unknown>).aired
  return typeof a === "string" && a !== "" && a <= on
}

function toEpisode(e: EntitySummary): EpisodeItem {
  return { ...e, season: Number(prop(e, "season") ?? 0), number: Number(prop(e, "number") ?? 0) }
}

const byNumber = (a: EpisodeItem, b: EpisodeItem) => a.season - b.season || a.number - b.number

function progressOf(episodes: EpisodeItem[], on: string) {
  const regular = episodes.filter((e) => e.season > 0)
  return {
    aired: regular.filter((e) => aired(e, on)).length,
    watched: regular.filter((e) => prop(e, "done") === true).length,
    seen: regular.filter((e) => aired(e, on) && prop(e, "done") === true).length,
  }
}

function fetchEpisodes(qc: QueryClient) {
  return qc.fetchQuery({
    queryKey: libraryKeys.allEpisodes,
    queryFn: async () => (await listAll("episode")).map(toEpisode),
    staleTime: 5_000,
  })
}

function byShow(episodes: EpisodeItem[]) {
  const map = new Map<string, EpisodeItem[]>()
  for (const e of episodes) if (e.parent_id) map.set(e.parent_id, [...(map.get(e.parent_id) ?? []), e])
  return map
}

function libraryList(qc: QueryClient, kind: MediaKind) {
  return {
    queryKey: libraryKeys.list(kind),
    queryFn: async (): Promise<LibraryItem[]> => {
      const [items, episodes] = await Promise.all([listAll(kind), kind === "show" ? fetchEpisodes(qc) : Promise.resolve([])])
      const shows = byShow(episodes)
      const on = today()
      return items
        .map((it) => {
          const p = progressOf(shows.get(it.id) ?? [], on)
          return { ...it, created_at: createdAt(it.id), episodes_aired: p.aired, episodes_watched: p.watched }
        })
        .sort((a, b) => b.created_at.localeCompare(a.created_at))
    },
  }
}

export function useLibrary(kind: MediaKind) {
  const qc = useQueryClient()
  return useQuery(libraryList(qc, kind))
}

const combineLibraries = (results: { data?: LibraryItem[]; isLoading: boolean }[]) => ({
  data: results.flatMap((r) => r.data ?? []).sort((a, b) => b.created_at.localeCompare(a.created_at)),
  isLoading: results.some((r) => r.isLoading),
})

export function useLibraries(kinds: readonly MediaKind[]) {
  const qc = useQueryClient()
  return useQueries({ queries: kinds.map((k) => libraryList(qc, k)), combine: combineLibraries })
}

export function useShowEpisodes(id: string, enabled = true) {
  return useQuery({
    queryKey: libraryKeys.episodes(id),
    queryFn: async () => (await listAll("episode", { parent_id: id })).map(toEpisode).sort(byNumber),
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
    queryKey: libraryKeys.upNext,
    queryFn: async (): Promise<UpNextEntry[]> =>
      (await unwrap(api.GET("/api/v1/media/up-next", { params: { query: { titles: true } } }))) ?? [],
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
    queryKey: ["library", "editions", id],
    enabled,
    queryFn: async () => (await unwrap(api.GET("/api/v1/books/{id}/editions", { params: { path: { id } } }))) ?? [],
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
    queryFn: async () => (await unwrap(api.GET("/api/v1/catalog/search", { params: { query: { q, kind } } }))) ?? [],
    enabled: q.trim().length >= 2,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  })
}

function useRefreshLibrary() {
  const qc = useQueryClient()
  return () => {
    qc.invalidateQueries({ queryKey: libraryKeys.all })
    qc.invalidateQueries({ queryKey: ["entity"] })
    qc.invalidateQueries({ queryKey: ["activity"] })
  }
}

async function getEntity(id: string) {
  return (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))).entity
}

const setStatus = (id: string, status: string) =>
  unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { properties: { status } } }))

async function settleShow(showId: string) {
  const [show, episodes] = await Promise.all([getEntity(showId), listAll("episode", { parent_id: showId })])
  if (show.type !== "show" && show.type !== "podcast") return
  const p = progressOf(episodes.map(toEpisode), today())
  const want = p.aired > 0 && p.seen === p.aired ? "done" : "in_progress"
  if (prop(show, "status") !== want) await setStatus(showId, want)
}

async function markWatched(ids: string[], done: boolean) {
  const shows = new Set<string>()
  for (const id of ids) {
    const e = await getEntity(id)
    const status = prop(e, "status")
    switch (e.type) {
      case "episode":
        await unwrap(api.POST("/api/v1/episodes/{id}/done", { params: { path: { id } }, body: { done } }))
        if (e.parent_id) shows.add(e.parent_id)
        break
      case "movie":
      case "book":
      case "game":
      case "article":
        if (done && status !== "done" && status !== "dropped") await setStatus(id, "done")
        break
      case "podcast":
        if (done && (status === "want" || status === "dropped" || !status)) await setStatus(id, "in_progress")
        break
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

export function mediaMeta(x: { metadata?: unknown }, key: string): unknown {
  const m = (x.metadata ?? {}) as Record<string, unknown>
  const ed = m.edition as Record<string, unknown> | undefined
  if (key === "poster" || key === "thumb") {
    const size = key === "thumb" ? "s" : "l"
    const pick = (src: unknown, cache: unknown) => {
      const c = cache as Record<string, unknown> | undefined
      return c && c.src === src && typeof c[size] === "string" ? c[size] : src
    }
    if (ed?.cover) return pick(ed.cover, ed.cover_cache)
    if (m.poster && typeof m.poster === "object") {
      const k = (m.poster as Record<string, unknown>)[size]
      return typeof k === "string" ? `/media/${k}` : m.poster_url
    }
    return pick(m.poster, m.poster_cache) ?? m.poster_url
  }
  if (ed && key === "pages" && typeof ed.pages === "number" && ed.pages > 0) return ed.pages
  return m[key]
}
