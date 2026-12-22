import { keepPreviousData, queryOptions, useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"
import { api, ApiError, unwrap } from "./client"
import { getItem, listAll, searchItems } from "./items"
import { keys, refresh } from "./keys"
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

const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone

export function useTree() {
  return useQuery({
    queryKey: keys.tree,
    queryFn: async () => (await Promise.all([listAll(["folder"]), listAll(["note"])])).flat(),
  })
}

export const entityQuery = (id: string) => queryOptions({ queryKey: keys.entity(id), queryFn: () => getItem(id) })

export const useEntity = (id: string) => useQuery(entityQuery(id))

async function searchEntities(q: string, types: readonly EntityType[] = [], limit = 20) {
  if (types.length <= 1) return searchItems(q, types, limit)
  return (await Promise.all(types.map((t) => searchItems(q, [t], limit)))).flat().slice(0, limit)
}

export function useSearch(q: string, types: readonly EntityType[] = [], enabled = true) {
  return useQuery({
    queryKey: [...keys.search, q, types],
    queryFn: () => searchEntities(q, types),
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

export function useCreateEntity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (item: NewEntity) => unwrap(api.POST("/api/v1/entities", { body: item })),
    onSuccess: (e) => {
      refresh(qc, e.type)
      qc.setQueryData(keys.entity(e.id), e)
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

export function useUpdateEntity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...change }: ItemChange & { id: string }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: toChange(change) })),
    onSuccess: (e, { title, parent_id, properties }) => {
      if (title !== undefined || parent_id !== undefined || properties !== undefined) refresh(qc, e.type)
      qc.setQueryData(keys.entity(e.id), e)
    },
  })
}

export function useDeleteEntity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (e: Pick<Entity, "id" | "type">) => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: e.id } } })),
    onSuccess: (_res, { id, type }) => {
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
      refresh(qc, e.type)
      qc.setQueryData(keys.entity(e.id), e)
    },
  })
}
