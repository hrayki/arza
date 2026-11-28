import { queryOptions, useQuery } from "@tanstack/react-query"
import { api, unwrap, type EntitySummary } from "@/api/client"
import type { CollectionKind } from "./kinds"

const collectionKey = (kind: CollectionKind) => ["library", "collection", kind] as const

export async function listAll(type: string) {
  const out: EntitySummary[] = []
  for (let offset = 0; ; offset += 500) {
    const page = (await unwrap(api.GET("/api/v1/entities", { params: { query: { type, limit: 500, offset } } }))) ?? []
    out.push(...page)
    if (page.length < 500) return out
  }
}

export const collectionQuery = (kind: CollectionKind) =>
  queryOptions({
    queryKey: collectionKey(kind),
    queryFn: async () => (await listAll(kind)).sort((a, b) => a.title.localeCompare(b.title, undefined, { sensitivity: "base" })),
  })

export function useCollection(kind: CollectionKind, enabled = true) {
  return useQuery({ ...collectionQuery(kind), enabled })
}
