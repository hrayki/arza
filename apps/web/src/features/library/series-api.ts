import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, unwrap } from "@/api/client"
import { keepItem, keys, refresh } from "@/api/keys"
import type { SeriesEntry, SeriesKind, SeriesProperties } from "@/api/schema"

export function useSeriesList(kind?: SeriesKind, enabled = true) {
  return useQuery({
    queryKey: [...keys.series, "list", kind ?? "all"],
    enabled,
    queryFn: () => unwrap(api.GET("/api/v1/series", { params: { query: { kind } } })),
  })
}

export function useSeriesDetail(id: string) {
  return useQuery({
    queryKey: [...keys.series, "detail", id],
    queryFn: () => unwrap(api.GET("/api/v1/series/{id}", { params: { path: { id } } })),
  })
}

export function useEntitySeries(id: string, enabled = true) {
  return useQuery({
    queryKey: [...keys.series, "entity", id],
    enabled,
    queryFn: () => unwrap(api.GET("/api/v1/entities/{id}/series", { params: { path: { id } } })),
  })
}

export function useCreateSeries() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ title, ...properties }: { title: string } & SeriesProperties) =>
      unwrap(api.POST("/api/v1/entities", { body: { type: "series", title, properties } })),
    onSuccess: (series) => {
      keepItem(qc, series)
      refresh(qc, "series")
    },
  })
}

export function useSetSeriesItems() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, items }: { id: string; items: SeriesEntry[] }) =>
      unwrap(api.PUT("/api/v1/series/{id}/items", { params: { path: { id } }, body: { items } })),
    onSuccess: () => refresh(qc, "series"),
  })
}
