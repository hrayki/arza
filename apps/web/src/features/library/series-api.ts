import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, unwrap, type Entity, type EntitySummary } from "@/api/client"
import { libraryKeys } from "./api"

export type SeriesKind = "book" | "movie" | "show" | "game" | "podcast"

type SeriesItemEntry = {
  item: EntitySummary
  position: number
  label?: string
}

export type SeriesView = {
  series: EntitySummary
  kind: SeriesKind
  collapse: boolean
  items: SeriesItemEntry[]
  done: number
  total: number
}

type SeriesDetail = {
  series: Entity
  kind: SeriesKind
  collapse: boolean
  items: SeriesItemEntry[]
  done: number
  total: number
}

type ItemSeriesContext = {
  series: EntitySummary
  kind: SeriesKind
  index: number
  total: number
  done: number
  label?: string
  prev?: SeriesItemEntry
  next?: SeriesItemEntry
  items: SeriesItemEntry[]
}

export const seriesKeys = {
  all: ["series"] as const,
  list: (kind?: string) => ["series", "list", kind ?? "all"] as const,
  detail: (id: string) => ["series", "detail", id] as const,
  forEntity: (id: string) => ["series", "entity", id] as const,
}

export function useSeriesList(kind?: SeriesKind, enabled = true) {
  return useQuery({
    queryKey: seriesKeys.list(kind),
    enabled,
    queryFn: async () =>
      ((await unwrap(api.GET("/api/v1/series", { params: { query: kind ? { kind } : {} } }))) ?? []) as unknown as SeriesView[],
  })
}

export function useSeriesDetail(id: string) {
  return useQuery({
    queryKey: seriesKeys.detail(id),
    queryFn: async () => (await unwrap(api.GET("/api/v1/series/{id}", { params: { path: { id } } }))) as unknown as SeriesDetail,
  })
}

export function useEntitySeries(id: string, enabled = true) {
  return useQuery({
    queryKey: seriesKeys.forEntity(id),
    enabled,
    queryFn: async () =>
      ((await unwrap(api.GET("/api/v1/entities/{id}/series", { params: { path: { id } } }))) ?? []) as unknown as ItemSeriesContext[],
  })
}

export function useCreateSeries() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ title, kind, collapse = false }: { title: string; kind: SeriesKind; collapse?: boolean }) =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: { type: "series", title, properties: { kind, ...(collapse ? { collapse: true } : {}) } },
        }),
      ),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: seriesKeys.all })
      qc.invalidateQueries({ queryKey: libraryKeys.all })
    },
  })
}

export function useSetSeriesItems() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ id, items }: { id: string; items: { id: string; position?: number; label?: string }[] }) =>
      (await unwrap(
        api.PUT("/api/v1/series/{id}/items", {
          params: { path: { id } },
          body: { items },
        }),
      )) as unknown as SeriesDetail,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: seriesKeys.all })
      qc.invalidateQueries({ queryKey: libraryKeys.all })
    },
  })
}
