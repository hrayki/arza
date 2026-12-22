import { keepPreviousData, queryOptions, useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"
import { letGoOf, saveFirst } from "@/lib/editing"
import { api, ApiError, unwrap } from "./client"
import { getItem, listAll, searchItems } from "./items"
import { keepItem, keys, refresh } from "./keys"
import type { Entity, EntityChange, EntityType, NewEntity } from "./schema"

export const meQuery = queryOptions({
  queryKey: keys.me,
  queryFn: async () => {
    const status = await unwrap(api.GET("/api/v1/auth/status"))
    if (!status.signed_in) throw new ApiError(401)
    return status
  },
  staleTime: 5 * 60_000,
})

export const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone

export const useNoteFolders = () => useQuery({ queryKey: keys.treeFolders, queryFn: () => listAll(["folder"]) })

export const entityQuery = (id: string) => queryOptions({ queryKey: keys.entity(id), queryFn: () => getItem(id) })

export const useEntity = (id: string, enabled = true) => useQuery({ ...entityQuery(id), enabled })

export function useSearch(q: string, types: readonly EntityType[] = [], enabled = true, limit = 20) {
  return useQuery({
    queryKey: [...keys.search, q, types, limit],
    queryFn: () => searchItems(q, types, limit),
    placeholderData: keepPreviousData,
    enabled,
  })
}

export function useCalendar(from: string, to: string) {
  return useQuery({
    queryKey: [...keys.calendar, from, to],
    queryFn: () => unwrap(api.GET("/api/v1/schedule", { params: { query: { from, to, tz: timeZone } } })),
    placeholderData: keepPreviousData,
  })
}

export const useDay = (date: string) =>
  useQuery({
    queryKey: [...keys.days, date],
    queryFn: () => unwrap(api.GET("/api/v1/days/{date}", { params: { path: { date }, query: { tz: timeZone } } })),
  })

export function useCreateEntity({ quiet = false } = {}) {
  const qc = useQueryClient()
  return useMutation({
    meta: { quiet },
    mutationFn: (item: NewEntity) => unwrap(api.POST("/api/v1/entities", { body: item })),
    onSuccess: (e) => {
      keepItem(qc, e)
      refresh(qc, e.type)
    },
  })
}

export type ItemChange = Pick<EntityChange, "title" | "body" | "properties"> & { version?: number; parent_id?: string }

function toChange({ version, parent_id, ...rest }: ItemChange): EntityChange {
  return {
    ...rest,
    ...(version !== undefined ? { expected_version: version } : {}),
    ...(parent_id !== undefined ? (parent_id ? { move_to: parent_id } : { clear_parent: true }) : {}),
  }
}

export function useUpdateEntity({ quiet = false } = {}) {
  const qc = useQueryClient()
  return useMutation({
    meta: { quiet },
    mutationFn: ({ id, ...change }: ItemChange & { id: string }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: toChange(change) })),
    onSuccess: (e) => {
      keepItem(qc, e)
      refresh(qc, e.type)
    },
  })
}

export function useDeleteEntity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ id }: Pick<Entity, "id" | "type">) => {
      await saveFirst(id)
      return unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id } } }))
    },
    onSuccess: (_res, { id, type }) => {
      letGoOf(id)
      qc.removeQueries({ queryKey: keys.entity(id) })
      refresh(qc, type)
    },
  })
}

export async function restoreDeleted(qc: QueryClient, { id, type }: Pick<Entity, "id" | "type">) {
  const [deleted] = await unwrap(api.GET("/api/v1/activity", { params: { query: { entity_id: id, action: "deleted", limit: 1 } } }))
  if (!deleted) throw new Error("Could not undo")
  await unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: deleted.id } } }))
  refresh(qc, type)
}

export function useAILock() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, locked }: { id: string; locked: boolean }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { locked } })),
    onSuccess: (e) => {
      keepItem(qc, e)
      refresh(qc, e.type)
    },
  })
}
