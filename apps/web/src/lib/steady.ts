import { useState } from "react"

export function useSteady<T>(list: T[], idOf: (item: T) => string): T[] {
  const [places] = useState(() => new Map<string, number>())
  for (const item of list) if (!places.has(idOf(item))) places.set(idOf(item), places.size)
  return list.toSorted((a, b) => (places.get(idOf(a)) ?? 0) - (places.get(idOf(b)) ?? 0))
}
