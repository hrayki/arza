import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"
import { format } from "date-fns"
import { api, unwrap, type Entity, type EntitySummary, type Relation } from "@/api/client"
import { KINDS, kindInfo, MEDIA_KINDS, type MediaKind } from "./kinds"

export type { MediaKind }

export type LibraryItem = EntitySummary & { created_at: string; episodes_aired: number; episodes_watched: number }
export type EpisodeItem = EntitySummary & { season: number; number: number }
type UpNextItem = { show: LibraryItem; next: EpisodeItem; episodes_aired: number; episodes_watched: number }
export type RelatedWork = Relation & {
  direction: "outgoing" | "incoming"
  other_id: string
  other_type: string
  title: string
  metadata: Record<string, unknown>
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
  relations: (id: string) => ["library", "relations", id] as const,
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

export function useLibrary(kind: MediaKind) {
  const qc = useQueryClient()
  return useQuery({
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
  })
}

export function useShowEpisodes(id: string, enabled = true) {
  return useQuery({
    queryKey: libraryKeys.episodes(id),
    queryFn: async () => (await listAll("episode", { parent_id: id })).map(toEpisode).sort(byNumber),
    enabled,
  })
}

export function useUpNext() {
  const qc = useQueryClient()
  return useQuery({
    queryKey: libraryKeys.upNext,
    queryFn: async () => {
      const [shows, episodes] = await Promise.all([listAll("show"), fetchEpisodes(qc)])
      const grouped = byShow(episodes)
      const on = today()
      const out: UpNextItem[] = []
      for (const sh of shows) {
        const eps = grouped.get(sh.id) ?? []
        const p = progressOf(eps, on)
        const status = prop(sh, "status")
        if (status !== "in_progress" && !(status !== "done" && status !== "dropped" && p.watched > 0)) continue
        const regular = eps.filter((e) => e.season > 0).sort(byNumber)
        let furthest = -1
        regular.forEach((e, i) => {
          if (prop(e, "done") === true) furthest = i
        })
        const pick = (from: number) => regular.slice(from).find((e) => prop(e, "done") !== true && aired(e, on))
        const next = pick(furthest + 1) ?? pick(0)
        if (next) {
          const show = { ...sh, created_at: createdAt(sh.id), episodes_aired: p.aired, episodes_watched: p.watched }
          out.push({ show, next, episodes_aired: p.aired, episodes_watched: p.watched })
        }
      }
      return out
    },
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
  if (show.type !== "show") return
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

export const RELATION_TYPES = [
  { id: "adaptation_of", out: "Adaptation of", in: "Adapted as" },
  { id: "remake_of", out: "Remake of", in: "Remade as" },
  { id: "sequel_of", out: "Sequel to", in: "Followed by" },
  { id: "prequel_of", out: "Prequel to", in: "Preceded by" },
  { id: "spin_off_of", out: "Spin-off of", in: "Spin-offs" },
] as const

const workRelation = (type: string) => RELATION_TYPES.some((t) => t.id === type)

export function useRelations(id: string) {
  return useQuery({
    queryKey: libraryKeys.relations(id),
    queryFn: async () => {
      const res = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))
      const works = (res.relations ?? []).filter((r) => workRelation(r.type))
      const found = await Promise.all(
        works.map(async (r): Promise<RelatedWork | null> => {
          const outgoing = r.source_id === id
          const other = outgoing ? r.target_id : r.source_id
          const e: Entity | null = await getEntity(other).catch(() => null)
          if (!e) return null
          return {
            ...r,
            direction: outgoing ? "outgoing" : "incoming",
            other_id: other,
            other_type: e.type,
            title: e.title,
            metadata: e.metadata,
          }
        }),
      )
      return found.filter((r): r is RelatedWork => r !== null)
    },
  })
}

export type LinkInput = { source_id: string; target_id: string; type: string; label?: string }

export function useLink() {
  const refresh = useRefreshLibrary()
  return useMutation({
    mutationFn: (body: LinkInput) => unwrap(api.POST("/api/v1/relations", { body })),
    onSuccess: refresh,
  })
}

export function useUnlink() {
  const refresh = useRefreshLibrary()
  return useMutation({
    mutationFn: (r: Pick<Relation, "source_id" | "target_id" | "type">) =>
      unwrap(api.DELETE("/api/v1/relations", { params: { query: { source_id: r.source_id, target_id: r.target_id, type: r.type } } })),
    onSuccess: refresh,
  })
}
