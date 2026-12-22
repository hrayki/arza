import { api, unwrap } from "./client"
import type { Entity, EntityType, operations } from "./schema"

export type EntityOf<T extends EntityType> = Extract<Entity, { type: T }>

export function isOneOf<T extends EntityType>(item: Entity, types: readonly T[]): item is EntityOf<T> {
  return types.some((t) => t === item.type)
}

type Narrowed = Omit<NonNullable<operations["listEntities"]["parameters"]["query"]>, "type" | "limit" | "offset">

const page = 500

export async function listAll<T extends EntityType>(types: readonly T[], narrowed: Narrowed = {}): Promise<EntityOf<T>[]> {
  const all = new Map<string, EntityOf<T>>()
  for (let offset = 0; ; offset += page) {
    const query = { ...narrowed, type: [...types], limit: page, offset }
    const got = await unwrap(api.GET("/api/v1/entities", { params: { query } }))
    for (const item of got) if (isOneOf(item, types)) all.set(item.id, item)
    if (got.length < page) return [...all.values()]
  }
}

export async function getItem(id: string): Promise<Entity> {
  return (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))).entity
}

export async function searchItems<T extends EntityType = EntityType>(q: string, types?: readonly T[], limit = 20) {
  return unwrap(api.GET("/api/v1/search", { params: { query: { q, type: types && [...types], limit } } }))
}
