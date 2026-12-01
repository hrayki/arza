import { keepPreviousData, queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, ApiError, unwrap, type Entity } from "./client"

export const keys = {
  me: ["me"] as const,
  tree: ["tree"] as const,
  entity: (id: string) => ["entity", id] as const,
  relations: (id: string) => ["relations", id] as const,
  search: (q: string, types: string[]) => ["search", q, types] as const,
  calendar: (from: string, to: string) => ["calendar", from, to] as const,
  calendarAll: ["calendar"] as const,
  tokens: ["tokens"] as const,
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

const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone

const page = 500

async function listEvery(type: string) {
  const out = []
  for (let offset = 0; ; offset += page) {
    const got = (await unwrap(api.GET("/api/v1/entities", { params: { query: { type, limit: page, offset } } }))) ?? []
    out.push(...got)
    if (got.length < page) return out
  }
}

export function useTree() {
  return useQuery({
    queryKey: keys.tree,
    queryFn: async () => (await Promise.all(["folder", "note"].map(listEvery))).flat(),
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
    queryFn: async () => (await unwrap(api.GET("/api/v1/schedule", { params: { query: { from, to, tz: timeZone } } }))) ?? [],
    placeholderData: keepPreviousData,
  })
}

type CreateBody = {
  type: string
  title?: string
  body?: string
  parent_id?: string
  properties?: Record<string, unknown>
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
      if (vars.title !== undefined || vars.parent_id !== undefined || vars.properties !== undefined) {
        invalidateLists(qc, e.type)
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
    },
  })
}
