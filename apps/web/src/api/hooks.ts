import { keepPreviousData, queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, ApiError, unwrap, type Entity } from "./client"

export const keys = {
  me: ["me"] as const,
  tree: ["tree"] as const,
  entity: (id: string) => ["entity", id] as const,
  backlinks: (id: string) => ["backlinks", id] as const,
  relations: (id: string) => ["relations", id] as const,
  activity: (id: string) => ["activity", id] as const,
  search: (q: string, types: string[]) => ["search", q, types] as const,
  calendar: (from: string, to: string) => ["calendar", from, to] as const,
  calendarAll: ["calendar"] as const,
  types: ["types"] as const,
  tokens: ["tokens"] as const,
  tags: ["tags"] as const,
}

export const meQuery = queryOptions({
  queryKey: keys.me,
  queryFn: async () => {
    const status = await unwrap(api.GET("/api/v1/auth/status"))
    if (!status.signed_in) throw new ApiError(401)
    return status
  },
  staleTime: 5 * 60_000,
})

export function useTree() {
  return useQuery({
    queryKey: keys.tree,
    queryFn: async () => {
      const [folders, notes] = await Promise.all(
        ["folder", "note"].map(
          async (type) => (await unwrap(api.GET("/api/v1/entities", { params: { query: { type, limit: 500 } } }))) ?? [],
        ),
      )
      return [...folders, ...notes]
    },
  })
}

export function useEntity(id: string) {
  const qc = useQueryClient()
  return useQuery({
    queryKey: keys.entity(id),
    queryFn: () => fetchEntity(qc, id),
  })
}

async function fetchEntity(qc: ReturnType<typeof useQueryClient>, id: string) {
  const res = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))
  qc.setQueryData(keys.relations(id), res.relations ?? [])
  return res.entity
}

export function useBacklinks(id: string) {
  return useQuery({
    queryKey: keys.backlinks(id),
    queryFn: async () => {
      const res = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))
      const sources = (res.relations ?? []).filter((r) => r.type === "links_to" && r.target_id === id).map((r) => r.source_id)
      const found = await Promise.all(
        [...new Set(sources)].map((source) =>
          unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: source } } })).then(
            (r) => r.entity,
            () => null,
          ),
        ),
      )
      return found.filter((e): e is Entity => e !== null)
    },
  })
}

export function useEntityActivity(id: string) {
  return useQuery({
    queryKey: keys.activity(id),
    queryFn: async () => (await unwrap(api.GET("/api/v1/activity", { params: { query: { entity_id: id, limit: 20 } } }))) ?? [],
  })
}

export async function searchEntities(q: string, types: string[] = [], limit = 20) {
  const run = async (type?: string) => (await unwrap(api.GET("/api/v1/search", { params: { query: { q, type, limit } } }))) ?? []
  if (types.length <= 1) return run(types[0])
  return (await Promise.all(types.map(run))).flat().slice(0, limit)
}

export function useSearch(q: string, types: string[] = [], enabled = true) {
  return useQuery({
    queryKey: keys.search(q, types),
    queryFn: () => searchEntities(q, types),
    placeholderData: keepPreviousData,
    enabled,
  })
}

export function useCalendar(from: string, to: string) {
  return useQuery({
    queryKey: keys.calendar(from, to),
    queryFn: async () => (await unwrap(api.GET("/api/v1/schedule", { params: { query: { from, to } } }))) ?? [],
    placeholderData: keepPreviousData,
  })
}

type CreateBody = {
  type: string
  title?: string
  body?: string
  parent_id?: string
  properties?: Record<string, unknown>
  tags?: string[]
}

export function useCreateEntity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateBody) => unwrap(api.POST("/api/v1/entities", { body: { ...body, title: body.title ?? "" } })),
    onSuccess: (e) => {
      qc.setQueryData(keys.entity(e.id), e)
      invalidateLists(qc, e.type)
    },
  })
}

export type UpdateBody = {
  version?: number
  title?: string
  body?: string
  parent_id?: string
  properties?: Record<string, unknown>
  tags?: string[]
}

function toUpdateInput({ version, parent_id, ...rest }: UpdateBody) {
  return {
    ...rest,
    ...(version !== undefined ? { expected_version: version } : {}),
    ...(parent_id !== undefined ? (parent_id ? { move_to: parent_id } : { clear_parent: true }) : {}),
  }
}

export function useUpdateEntity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...body }: UpdateBody & { id: string }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: toUpdateInput(body) })),
    onSuccess: (e, vars) => {
      qc.setQueryData(keys.entity(e.id), e)
      qc.invalidateQueries({ queryKey: keys.activity(e.id) })
      if (vars.title !== undefined || vars.parent_id !== undefined || vars.properties !== undefined) {
        invalidateLists(qc, e.type)
      }
      if (vars.body !== undefined || vars.tags !== undefined) {
        qc.invalidateQueries({ queryKey: ["backlinks"] })
        qc.invalidateQueries({ queryKey: keys.tags })
      }
    },
  })
}

export function useDeleteEntity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (e: Pick<Entity, "id" | "type">) => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: e.id } } })),
    onSuccess: (_res, e) => {
      qc.removeQueries({ queryKey: keys.entity(e.id) })
      invalidateLists(qc, e.type)
    },
  })
}

function invalidateLists(qc: ReturnType<typeof useQueryClient>, type: string) {
  if (type === "event") qc.invalidateQueries({ queryKey: keys.calendarAll })
  else qc.invalidateQueries({ queryKey: keys.tree })
  qc.invalidateQueries({ queryKey: ["search"] })
}

export function useAILock() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, locked }: { id: string; locked: boolean }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { locked } })),
    onSuccess: (e) => {
      qc.setQueryData(keys.entity(e.id), e)
      qc.invalidateQueries({ queryKey: keys.tree })
      qc.invalidateQueries({ queryKey: ["files"] })
      qc.invalidateQueries({ queryKey: ["permissions", "hidden"] })
    },
  })
}
