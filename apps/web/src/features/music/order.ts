import type { Song } from "@/api/schema"

type Picked = { song: Song; after: number }

export type Entry = number | Picked

export type Playing = { entries: Entry[]; place: number }

export const everyone = (size: number): Entry[] => Array.from({ length: size }, (_, i) => i)

const isPicked = (entry: Entry): entry is Picked => typeof entry === "object"

const anchorOf = (entry: Entry) => (isPicked(entry) ? entry.after : entry)

const waiting = ({ entries, place }: Playing): Entry[] =>
  entries
    .slice(place + 1)
    .filter(isPicked)
    .map(({ song }) => ({ song, after: anchorOf(entries[place]) }))

export function mix(entries: Entry[]): Entry[] {
  const out = [...entries]
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[out[i], out[j]] = [out[j], out[i]]
  }
  return out
}

export function shuffled(now: Playing, size: number): Playing {
  const here = now.entries[now.place]
  return { entries: [here, ...waiting(now), ...mix(everyone(size).filter((entry) => entry !== here))], place: 0 }
}

export function inOrder(now: Playing, size: number): Playing {
  const here = now.entries[now.place]
  const next = anchorOf(here) + 1
  const extra = isPicked(here) ? [here, ...waiting(now)] : waiting(now)
  return { entries: everyone(size).toSpliced(next, 0, ...extra), place: isPicked(here) ? next : next - 1 }
}

export function withNext({ entries, place }: Playing, song: Song): Entry[] {
  return entries.toSpliced(place + 1, 0, { song, after: anchorOf(entries[place]) })
}

export function grown(entries: Entry[], size: number, mixed: boolean): Entry[] {
  const known = new Set(entries)
  const more = everyone(size).filter((entry) => !known.has(entry))
  return [...entries, ...(mixed ? mix(more) : more)]
}
