import type { Around, Linked } from "./around"

const fresh = 60_000

const known = new Map<string, { at: number; item: Promise<Linked | undefined>; now?: Linked }>()

export function linkedItem(look: Around["look"], id: string, then: (item: Linked) => void) {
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
