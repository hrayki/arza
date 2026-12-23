import { api, ApiError, unwrap } from "@/api/client"
import { lookOf } from "@/lib/type-icon"

type Linked = { title: string; kind: string } | null

const fresh = 60_000

const known = new Map<string, { at: number; item: Promise<Linked | undefined>; now?: Linked }>()

async function look(id: string): Promise<Linked | undefined> {
  try {
    const { entity } = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))
    return { title: entity.title || "Untitled", kind: lookOf(entity.type).name }
  } catch (err) {
    return err instanceof ApiError && err.status === 404 ? null : undefined
  }
}

export function linkedItem(id: string, then: (item: Linked) => void) {
  let entry = known.get(id)
  if (entry?.now !== undefined) then(entry.now)
  if (entry && Date.now() - entry.at < fresh) {
    if (entry.now === undefined) void entry.item.then((item) => item !== undefined && then(item))
    return
  }
  const asked = { at: Date.now(), item: look(id), now: entry?.now }
  entry = asked
  known.set(id, asked)
  void asked.item.then((item) => {
    if (item === undefined) {
      known.delete(id)
      return
    }
    asked.now = item
    then(item)
  })
}
